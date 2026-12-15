package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var keyPattern = regexp.MustCompile("^[a-zA-Z0-9._:-]{1,128}$")
var errKeyConflict = errors.New("idempotency key already used for different input")

type runInput struct {
	Task    string                     `json:"task"`
	Context map[string]json.RawMessage `json:"context"`
}

func (a *authAPI) submitRun(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	var key pgtype.Text
	if len(keys) > 0 {
		if len(keys) != 1 || !keyPattern.MatchString(keys[0]) {
			reject(w, 400)
			return
		}
		key = pgtype.Text{String: keys[0], Valid: true}
	}
	var in runInput
	if !decode(w, r, &in) {
		return
	}
	in.Task = strings.TrimSpace(in.Task)
	if in.Task == "" || strings.ContainsRune(in.Task, 0) {
		reject(w, 400)
		return
	}
	if in.Context == nil {
		in.Context = map[string]json.RawMessage{}
	}
	input, err := json.Marshal(in)
	if err != nil {
		reject(w, 400)
		return
	}

	ctx := r.Context()
	var run db.InsertRunRow
	err = pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		var err error
		run, err = enqueueRun(ctx, a.q.WithTx(tx), db.InsertRunParams{
			UserID: p.owner, AgentID: id, IdempotencyKey: key, Input: input,
		})
		return err
	})
	if err != nil {
		var pgErr *pgconn.PgError
		switch {
		case errors.Is(err, errKeyConflict):
			reject(w, 409)
		case errors.Is(err, pgx.ErrNoRows):
			reject(w, 404)
		case errors.As(err, &pgErr) && (pgErr.Code == "22P05" || pgErr.Code == "22003" || pgErr.Code == "22P02"):
			reject(w, 400)
		default:
			reject(w, 503)
		}
		return
	}
	url := "/v1/runs/" + run.ID.String()
	w.Header().Set("Location", url)
	respond(w, 202, map[string]any{"run_id": run.ID, "status": run.Status, "status_url": url})
}

// All queries use the same READ COMMITTED transaction. A separate lookup after
// ON CONFLICT can see a competing transaction that committed during the insert.
func enqueueRun(ctx context.Context, q *db.Queries, args db.InsertRunParams) (db.InsertRunRow, error) {
	lookup := func() (db.InsertRunRow, error) {
		prior, err := q.FindSubmission(ctx, db.FindSubmissionParams{
			UserID: args.UserID, AgentID: args.AgentID, IdempotencyKey: args.IdempotencyKey, Column4: args.Input,
		})
		if err != nil {
			return db.InsertRunRow{}, err
		}
		if !prior.Matches.Valid || !prior.Matches.Bool {
			return db.InsertRunRow{}, errKeyConflict
		}
		return db.InsertRunRow{ID: prior.ID, Status: prior.Status}, nil
	}
	// Retries of accepted work survive edits and archival.
	if args.IdempotencyKey.Valid {
		if prior, err := lookup(); !errors.Is(err, pgx.ErrNoRows) {
			return prior, err
		}
	}
	agent, err := q.LockActiveAgent(ctx, db.LockActiveAgentParams{ID: args.AgentID, UserID: args.UserID})
	if errors.Is(err, pgx.ErrNoRows) && args.IdempotencyKey.Valid {
		// A competing submission and archive may both have committed since lookup.
		return lookup()
	}
	if err != nil {
		return db.InsertRunRow{}, err
	}
	args.AgentSnapshot, err = json.Marshal(agentView(agent))
	if err != nil {
		return db.InsertRunRow{}, err
	}
	run, err := q.InsertRun(ctx, args)
	if errors.Is(err, pgx.ErrNoRows) && args.IdempotencyKey.Valid {
		return lookup()
	}
	if err != nil {
		return db.InsertRunRow{}, err
	}
	if err := q.SnapshotGrants(ctx, run.ID); err != nil {
		return db.InsertRunRow{}, err
	}
	if err := q.Enqueue(ctx, run.ID); err != nil {
		return run, err
	}
	return run, recordEvent(ctx, q, run.ID, 0)
}

func (a *authAPI) runStatus(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	row, err := a.q.RunStatus(r.Context(), db.RunStatusParams{ID: id, UserID: p.owner})
	if errors.Is(err, pgx.ErrNoRows) {
		reject(w, 404)
		return
	}
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, row)
}

func (a *authAPI) runResult(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	row, err := a.q.RunResult(r.Context(), db.RunResultParams{ID: id, UserID: p.owner})
	if errors.Is(err, pgx.ErrNoRows) {
		reject(w, 404)
		return
	}
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"status": row.Status, "result": json.RawMessage(row.Result)})
}
