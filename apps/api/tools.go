package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"agentos.local/api/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var errToolDenied = errors.New("tool unavailable")

type registeredTool struct {
	lab, mandatory bool
	version        int32
	valid          func(map[string]string) bool
	execute        func(context.Context, *db.Queries, map[string]string, string) (json.RawMessage, error)
}

var registry = map[string]registeredTool{
	"check_health": {
		version: 1,
		valid: func(args map[string]string) bool {
			return len(args) == 1 && args["service"] == "agentos-db"
		},
		execute: func(ctx context.Context, q *db.Queries, _ map[string]string, _ string) (json.RawMessage, error) {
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

func (a *authAPI) toggleTool(w http.ResponseWriter, r *http.Request, p principal) {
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
	ctx := r.Context()
	name := chi.URLParam(r, "name")
	var n int64
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		var err error
		n, err = q.SetToolEnabled(ctx, db.SetToolEnabledParams{Name: name, Enabled: in.Enabled.value})
		if err != nil || n == 0 {
			return err
		}
		return auditSecurity(ctx, q, p, "tool.configured", map[string]any{"tool": name, "enabled": in.Enabled.value})
	})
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
		Gate  field[[]string] `json:"require_approval"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !in.Allow.set || len(in.Allow.value)+len(in.Gate.value) > 16 {
		reject(w, 400)
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		if _, err := q.LockPolicyOwner(ctx, db.LockPolicyOwnerParams{ID: id, UserID: p.owner}); err != nil {
			return err
		}
		agent, err := q.GetAgent(ctx, db.GetAgentParams{UserID: p.owner, ID: id})
		if err != nil {
			return err
		}
		if err := q.ClearPolicy(ctx, id); err != nil {
			return err
		}
		seen := map[string]bool{}
		for i, name := range append(in.Allow.value, in.Gate.value...) {
			if !profileAllows(agent.Name, name) || seen[name] || registry[name].version == 0 || (i < len(in.Allow.value) && registry[name].mandatory) {
				return errToolDenied
			}
			seen[name] = true
			n, err := q.AllowTool(ctx, db.AllowToolParams{AgentID: id, Name: name, Gate: i >= len(in.Allow.value), ExpectedVersion: registry[name].version})
			if err != nil {
				return err
			}
			if n != 1 {
				return errToolDenied
			}
		}
		return auditSecurity(ctx, q, p, "policy.replaced", map[string]any{"agent_id": id, "allow": in.Allow.value, "require_approval": in.Gate.value})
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
	args := in.Arguments.value

	ctx := r.Context()
	var output json.RawMessage
	var paused bool
	var refused int
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		receipt := db.LockToolClaimParams{
			ID: id, WorkerID: pgtype.Text{String: in.Worker, Valid: true}, FencingToken: in.Fence,
		}
		claim, err := q.LockToolClaim(ctx, receipt)
		if err != nil {
			return err
		}
		fields := map[string]any{"sequence": in.Sequence}
		if found {
			fields["tool"] = in.Name
			fields["version"] = in.Version
		}
		block := func(status int, reason string) error {
			refused = status
			fields["reason"] = reason
			return auditRun(ctx, q, claim.RunID, "worker", "policy.denied", fields)
		}
		if !found || handler.valid == nil || in.Version != handler.version {
			return block(403, "tool")
		}
		if !handler.valid(args) {
			return block(400, "arguments")
		}
		if handler.lab != (claim.Instance != "") || (handler.lab && claim.Instance != demoInstance()) {
			return block(403, "lab_unavailable")
		}
		facts, err := q.PolicyFacts(ctx, db.PolicyFactsParams{ID: claim.RunID, Name: in.Name})
		if errors.Is(err, pgx.ErrNoRows) {
			return block(403, "permission")
		}
		if err != nil {
			return err
		}
		history, err := q.ReadSteps(ctx, claim.RunID)
		if err != nil {
			return err
		}
		arguments, err := json.Marshal(args)
		if err != nil {
			return err
		}
		d := evaluatePolicy(in, facts, claim.Budget, history)
		// A prior pause stays binding even if the live gate was relaxed.
		// Consumption rolls back with the tool result on any subsequent error.
		if d.outcome == allow || d.outcome == requireApproval {
			action, lookup := q.OpenAction(ctx, claim.RunID)
			switch {
			case lookup == nil:
				n, err := q.ConsumeApproval(ctx, db.ConsumeApprovalParams{ID: action, RunID: claim.RunID, Sequence: in.Sequence, ToolName: in.Name, Version: in.Version, Args: arguments})
				if err != nil {
					return err
				}
				if n != 1 {
					return block(403, "approval")
				}
				fields["approval_id"] = action
				d = decision{allow, "approved"}
			case !errors.Is(lookup, pgx.ErrNoRows):
				return lookup
			}
		}
		// A concurrent configuration update may have delayed the tool lock.
		// Recheck the database clock before executing or pausing the action.
		if _, err := q.LockToolClaim(ctx, receipt); err != nil {
			return err
		}
		fields["reason"] = d.reason
		switch d.outcome {
		case requireApproval:
			n, err := q.PauseAction(ctx, db.PauseActionParams{RunID: claim.RunID, Seq: in.Sequence, ToolName: in.Name, Version: in.Version, Arguments: arguments})
			if err != nil {
				return err
			}
			if n != 1 {
				return errStepConflict
			}
			paused = true
			if err := auditRun(ctx, q, claim.RunID, "worker", "policy.require_approval", fields); err != nil {
				return err
			}
			return recordEvent(ctx, q, claim.RunID, 0, "worker")
		case allow:
			op := ""
			if handler.mandatory || (in.Name == "check_dependency_health" && restartProposed(history)) {
				op = fmt.Sprintf("%s/%d", claim.RunID.String(), in.Sequence)
			}
			started := time.Now()
			output, err = handler.execute(ctx, q, args, op)
			if err != nil {
				return err
			}
			fields["latency_ms"] = float64(time.Since(started).Microseconds()) / 1000
			if err := auditRun(ctx, q, claim.RunID, "worker", "policy.allowed", fields); err != nil {
				return err
			}
		default:
			if d.reason == "proposal" {
				return block(409, d.reason)
			}
			return block(403, d.reason)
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
	case refused != 0:
		reject(w, refused)
	case paused:
		respond(w, 202, map[string]any{"decision": requireApproval})
	default:
		respond(w, 200, output)
	}
}
