package main

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"

	"agentos.local/api/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var errToolDenied = errors.New("tool unavailable")

type registeredTool struct {
	version int32
	valid   func(map[string]string) bool
	execute func(context.Context, *db.Queries, map[string]string) (json.RawMessage, error)
}

var registry = map[string]registeredTool{
	"check_health": {
		version: 1,
		valid: func(args map[string]string) bool {
			return len(args) == 1 && args["service"] == "agentos-db"
		},
		execute: func(ctx context.Context, q *db.Queries, _ map[string]string) (json.RawMessage, error) {
			if _, err := q.ProbeDatabase(ctx); err != nil {
				return nil, err
			}
			return json.RawMessage(`{"service":"agentos-db","status":"ok"}`), nil
		},
	},
}

func toolViews(rows []db.Tool) []map[string]any {
	views := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		if registry[t.Name].version != t.Version {
			continue
		}
		views = append(views, map[string]any{"name": t.Name, "version": t.Version, "enabled": t.Enabled, "description": t.Description, "parameters": json.RawMessage(t.InputSchema)})
	}
	return views
}

func (a *authAPI) catalog(w http.ResponseWriter, r *http.Request, _ principal) {
	rows, err := a.q.ToolCatalog(r.Context())
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"tools": toolViews(rows)})
}

func (a *authAPI) toggleTool(w http.ResponseWriter, r *http.Request, _ principal) {
	var in struct {
		Enabled field[bool] `json:"enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !in.Enabled.set {
		reject(w, 400)
		return
	}
	n, err := a.q.SetToolEnabled(r.Context(), db.SetToolEnabledParams{Name: chi.URLParam(r, "name"), Enabled: in.Enabled.value})
	if err != nil {
		reject(w, 503)
		return
	}
	if n == 0 {
		reject(w, 404)
		return
	}
	w.WriteHeader(204)
}

func (a *authAPI) setPolicy(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	var in struct {
		Allow field[[]string] `json:"allow"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !in.Allow.set || len(in.Allow.value) > 16 {
		reject(w, 400)
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		if _, err := q.LockPolicyOwner(ctx, db.LockPolicyOwnerParams{ID: id, UserID: p.owner}); err != nil {
			return err
		}
		if err := q.ClearPolicy(ctx, id); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, name := range in.Allow.value {
			if seen[name] || registry[name].version == 0 {
				return errToolDenied
			}
			seen[name] = true
			n, err := q.AllowTool(ctx, db.AllowToolParams{AgentID: id, Name: name})
			if err != nil {
				return err
			}
			if n != 1 {
				return errToolDenied
			}
		}
		return nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		reject(w, 404)
	case errors.Is(err, errToolDenied):
		reject(w, 400)
	case err != nil:
		reject(w, 503)
	default:
		w.WriteHeader(204)
	}
}

type toolRequest struct {
	Sequence  int32                    `json:"sequence"`
	Worker    string                   `json:"worker_id"`
	Fence     int64                    `json:"fencing_token"`
	Name      string                   `json:"name"`
	Version   int32                    `json:"version"`
	Arguments field[map[string]string] `json:"arguments"`
}

// A result must correspond to the next pending call in the saved proposal.
// Replay uses the same order, including when a worker changes mid-batch.
func matchesProposal(history []db.ReadStepsRow, in toolRequest) bool {
	i := len(history) - 1
	for i >= 0 && history[i].Kind == "tool_result" {
		i--
	}
	if i < 0 || history[i].Kind != "tools" {
		return false
	}
	var proposal struct {
		Calls []json.RawMessage `json:"calls"`
	}
	index := len(history) - 1 - i
	if json.Unmarshal(history[i].Payload, &proposal) != nil || index >= len(proposal.Calls) {
		return false
	}
	var call struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	return json.Unmarshal(proposal.Calls[index], &call) == nil && call.Name == in.Name && maps.Equal(call.Arguments, in.Arguments.value)
}

// Only compiled, versioned handlers can run. The model cannot supply a URL,
// database command or executable. This validator mirrors check_health v1.
func (a *authAPI) invokeTool(w http.ResponseWriter, r *http.Request) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	var in toolRequest
	if !decode(w, r, &in) {
		return
	}
	if !workerName.MatchString(in.Worker) || in.Fence < 1 || in.Sequence < 1 || in.Sequence > 64 {
		reject(w, 400)
		return
	}
	handler, found := registry[in.Name]
	if !found || in.Version != handler.version {
		reject(w, 403)
		return
	}
	args := in.Arguments.value
	if !handler.valid(args) {
		reject(w, 400)
		return
	}

	ctx := r.Context()
	var output json.RawMessage
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		claim, err := q.LockToolClaim(ctx, db.LockToolClaimParams{
			ID: id, WorkerID: pgtype.Text{String: in.Worker, Valid: true}, FencingToken: in.Fence,
		})
		if err != nil {
			return err
		}
		tools, err := q.OfferedTools(ctx, claim.RunID)
		if err != nil {
			return err
		}
		allowed := false
		for _, t := range tools {
			if t.Name == in.Name && t.Version == in.Version {
				allowed = true
			}
		}
		if !allowed {
			return errToolDenied
		}
		count, err := q.CountToolCalls(ctx, claim.RunID)
		if err != nil {
			return err
		}
		if count >= int64(claim.Budget) {
			return errToolDenied
		}
		history, err := q.ReadSteps(ctx, claim.RunID)
		if err != nil {
			return err
		}
		if int(in.Sequence) != len(history)+1 || !matchesProposal(history, in) {
			return errStepConflict
		}
		output, err = handler.execute(ctx, q, args)
		if err != nil {
			return err
		}
		arguments, err := json.Marshal(args)
		if err != nil {
			return err
		}
		if err := q.RecordToolCall(ctx, db.RecordToolCallParams{
			RunID: claim.RunID, ToolName: in.Name, Version: in.Version, Arguments: arguments, Result: output,
		}); err != nil {
			return err
		}
		// A tool result and its checkpoint must commit together.
		return appendStep(ctx, q, claim.RunID, in.Sequence, "tool_result", output)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, errStepConflict):
		reject(w, 409)
	case errors.Is(err, errToolDenied):
		reject(w, 403)
	case err != nil:
		reject(w, 503)
	default:
		respond(w, 200, output)
	}
}
