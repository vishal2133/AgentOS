package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"

	"agentos.local/api/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var workerName = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")
var workerSecret = regexp.MustCompile("^[a-f0-9]{64}$")

// Service credentials are separate from operator sessions and application keys.
func withWorkers(public http.Handler, store database, token string) http.Handler {
	if token == "" {
		return public
	}
	if !workerSecret.MatchString(token) {
		panic("AGENTOS_WORKER_TOKEN must be 64 lowercase hex characters")
	}
	api := &authAPI{store: store, q: db.New(store)}
	r := chi.NewRouter()
	r.Route("/internal/jobs", func(r chi.Router) {
		r.Use(middleware.Timeout(5 * time.Second))
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				headers := r.Header.Values("Authorization")
				if len(headers) != 1 || subtle.ConstantTimeCompare([]byte(headers[0]), []byte("Bearer "+token)) != 1 {
					reject(w, 401)
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		r.Post("/claim", api.claim)
		r.Post("/providers", reportProviders)
		r.Post("/{id}/heartbeat", api.heartbeat)
		r.Post("/{id}/draft", api.draftChat)
		r.Post("/{id}/tools", api.invokeTool)
		r.Post("/{id}/finish", api.finish)
		r.Post("/{id}/steps", api.checkpoint)
	})
	r.Mount("/", public)
	return r
}

func (a *authAPI) claim(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Worker string `json:"worker_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !workerName.MatchString(in.Worker) {
		reject(w, 400)
		return
	}
	ctx := r.Context()
	var job db.ClaimNextRow
	var run db.StartRunRow
	var tools []db.Tool
	var history []db.ReadStepsRow
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		var err error
		job, err = q.ClaimNext(ctx, pgtype.Text{String: in.Worker, Valid: true})
		if err != nil {
			return err
		}
		run, err = q.StartRun(ctx, job.RunID)
		if err == nil {
			run.Input, err = hydrateDocuments(ctx, tx, job.RunID, run.Input)
		}
		if err == nil {
			tools, err = q.OfferedTools(ctx, job.RunID)
		}
		if err == nil {
			history, err = q.ReadSteps(ctx, job.RunID)
		}
		if err == nil {
			return recordEvent(ctx, q, job.RunID, 0, "worker")
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) && !job.ID.Valid {
		w.WriteHeader(204)
		return
	}
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{
		"tools": toolViews(tools),
		"steps": stepViews(history, true),
		"job":   job, "input": json.RawMessage(run.Input), "agent": json.RawMessage(run.AgentSnapshot),
	})
}

func (a *authAPI) finish(w http.ResponseWriter, r *http.Request) {
	var id pgtype.UUID
	if id.Scan(chi.URLParam(r, "id")) != nil {
		reject(w, 400)
		return
	}
	var in struct {
		Worker  string                     `json:"worker_id"`
		Fence   int64                      `json:"fencing_token"`
		Outcome string                     `json:"outcome"`
		Result  map[string]json.RawMessage `json:"result"`
	}
	if !decode(w, r, &in) {
		return
	}
	var reason string
	if in.Outcome == "retry" {
		if json.Unmarshal(in.Result["error"], &reason) != nil || (reason != "transient" && reason != "rate_limit") {
			reject(w, 400)
			return
		}
	}
	if !workerName.MatchString(in.Worker) || in.Fence <= 0 || (in.Outcome != "completed" && in.Outcome != "failed" && in.Outcome != "retry") || in.Result == nil {
		reject(w, 400)
		return
	}
	result, err := json.Marshal(in.Result)
	if err != nil {
		reject(w, 400)
		return
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		if in.Outcome == "retry" {
			_, err := q.LockRetry(ctx, db.LockRetryParams{ID: id, WorkerID: pgtype.Text{String: in.Worker, Valid: true}, FencingToken: in.Fence})
			if err != nil {
				return err
			}
			return recoverLocked(ctx, q, id, reason)
		}
		run, err := q.FinishJob(ctx, db.FinishJobParams{
			JobID: id, WorkerID: pgtype.Text{String: in.Worker, Valid: true}, FencingToken: in.Fence, Outcome: in.Outcome,
		})
		if err != nil {
			return err
		}
		n, err := q.FinishRun(ctx, db.FinishRunParams{ID: run, Status: in.Outcome, Result: result})
		if err == nil && n != 1 {
			return pgx.ErrNoRows
		}
		if err != nil {
			return err
		}
		return recordEvent(ctx, q, run, 0, "worker")
	})
	if errors.Is(err, pgx.ErrNoRows) {
		reject(w, 409)
		return
	}
	if err != nil {
		reject(w, 503)
		return
	}
	w.WriteHeader(204)
}
