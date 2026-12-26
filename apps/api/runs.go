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
var errFallback = errors.New("incompatible fallback limits")

type fallbackProvider string

func (f *fallbackProvider) UnmarshalJSON(raw []byte) error {
	var name string
	if *f != "" || json.Unmarshal(raw, &name) != nil || name != "groq" {
		return errFallback
	}
	*f = "groq"
	return nil
}

type runInput struct {
	documentMode bool
	AllowGroq    bool                       `json:"allowGroq,omitempty"`
	Workflow     string                     `json:"workflow,omitempty"`
	Instance     string                     `json:"instance,omitempty"`
	Fallback     fallbackProvider           `json:"fallback,omitempty"`
	Task         string                     `json:"task"`
	Context      map[string]json.RawMessage `json:"context"`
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
	if (in.AllowGroq || in.Fallback != "" || in.Workflow != "") && p.sessionHash == nil {
		reject(w, 403)
		return
	}
	in.Task = strings.TrimSpace(in.Task)
	if in.Instance != "" || (in.Workflow != "" && (in.Workflow != "incident" || in.Fallback != "")) {
		reject(w, 400)
		return
	}
	if in.Workflow == "incident" {
		in.Instance = demoInstance()
		if in.Instance == "" {
			reject(w, 503)
			return
		}
	}
	if in.Task == "" || strings.ContainsRune(in.Task, 0) {
		reject(w, 400)
		return
	}
	if in.AllowGroq && (in.Workflow != "" || in.Fallback != "" || len(in.Context) != 0) {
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
		run, err = enqueueRun(ctx, a.q.WithTx(tx), p.actor(), in, db.InsertRunParams{
			UserID: p.owner, AgentID: id, IdempotencyKey: key, Input: input,
		})
		return err
	})
	if err != nil {
		var pgErr *pgconn.PgError
		switch {
		case errors.Is(err, errKeyConflict):
			reject(w, 409)
		case errors.Is(err, errFallback):
			reject(w, 400)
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
func enqueueRun(ctx context.Context, q *db.Queries, actor string, in runInput, args db.InsertRunParams) (db.InsertRunRow, error) {
	fallback := in.Fallback
	originalInput := args.Input
	lookup := func() (db.InsertRunRow, error) {
		prior, err := q.FindSubmission(ctx, db.FindSubmissionParams{
			UserID: args.UserID, AgentID: args.AgentID, IdempotencyKey: args.IdempotencyKey, Column4: args.Input,
		})
		if err != nil {
			return db.InsertRunRow{}, err
		}
		// The server may have added the selected provider to an opted-in
		// submission. Compare both forms without rerouting an accepted request.
		if in.AllowGroq && !prior.Matches.Bool {
			routed := in
			routed.Fallback = "preferred"
			raw, e := json.Marshal(routed)
			if e != nil {
				return db.InsertRunRow{}, e
			}
			if in.Fallback == "preferred" {
				raw = originalInput
			}
			prior, err = q.FindSubmission(ctx, db.FindSubmissionParams{UserID: args.UserID, AgentID: args.AgentID, IdempotencyKey: args.IdempotencyKey, Column4: raw})
			if err != nil {
				return db.InsertRunRow{}, err
			}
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
	profile := profileFor(agent.Name)
	if in.AllowGroq {
		if actor != "operator" || (profile.Route != "groq" && profile.Route != "auto") {
			return db.InsertRunRow{}, errFallback
		}
		in.documentMode = true
		agent.MaxToolCalls = 0
		if profile.preferGroq(in.Task) {
			fallback = "preferred"
			in.Fallback = fallback
			args.Input, err = json.Marshal(in)
			if err != nil {
				return db.InsertRunRow{}, err
			}
		}
	}
	if fallback == "preferred" {
		if !in.documentMode || !profile.preferGroq(in.Task) || actor != "operator" {
			return db.InsertRunRow{}, errFallback
		}
		agent.MaxToolCalls = 0
	} else if fallback != "" && (agent.MaxToolCalls != 0 || agent.MaxIterations < 2 || agent.MaxRetries < 1) {
		return db.InsertRunRow{}, errFallback
	}
	if in.Workflow == "incident" && ((profile.Route != "" && !strings.EqualFold(agent.Name, investigator)) || agent.MaxIterations < 4 || agent.MaxToolCalls < 8) {
		return db.InsertRunRow{}, errFallback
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
	if !in.documentMode && (profile.Route == "" || (in.Workflow == "incident" && strings.EqualFold(agent.Name, investigator))) {
		if err := q.SnapshotGrants(ctx, run.ID); err != nil {
			return db.InsertRunRow{}, err
		}
	}
	if profile.Route != "" && in.Workflow == "incident" {
		offered, e := q.OfferedTools(ctx, run.ID)
		if e != nil {
			return run, e
		}
		for _, tool := range offered {
			if !profileAllows(agent.Name, tool.Name) {
				return run, errToolDenied
			}
		}
	}
	if err := q.Enqueue(ctx, run.ID); err != nil {
		return run, err
	}
	if fallback != "" {
		kind := "fallback.authorized"
		if fallback == "preferred" {
			kind = "provider.authorized"
		}
		if err := auditRun(ctx, q, run.ID, actor, kind, map[string]any{"provider": "groq"}); err != nil {
			return run, err
		}
	}
	return run, recordEvent(ctx, q, run.ID, 0, actor)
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
