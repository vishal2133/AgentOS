package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"agentos.local/api/internal/db"
	"agentos.local/api/internal/demo"
	"github.com/jackc/pgx/v5"
)

var errApprovalConflict = errors.New("approval unavailable")

func (a *authAPI) approvals(w http.ResponseWriter, r *http.Request, p principal) {
	filter := r.URL.Query().Get("status")
	switch filter {
	case "", "pending", "approved", "consumed", "denied", "expired":
	default:
		reject(w, 400)
		return
	}
	var offset int32
	if raw := r.URL.Query().Get("offset"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 31)
		if err != nil {
			reject(w, 400)
			return
		}
		offset = int32(n)
	}
	rows, err := a.q.ListApprovals(r.Context(), db.ListApprovalsParams{UserID: p.owner, FilterStatus: filter, SkipRows: offset})
	if err != nil {
		reject(w, 503)
		return
	}
	type view struct {
		db.ListApprovalsRow
		Arguments json.RawMessage `json:"arguments"`
		Evidence  string          `json:"evidence,omitempty"`
	}
	actions := make([]view, 0, len(rows))
	for _, row := range rows {
		item := view{ListApprovalsRow: row, Arguments: row.Arguments}
		if row.ToolName == demo.Restart {
			item.Evidence = "Demo backend running [1], HTTP 500 [2], database unavailable log [3], simulated database HTTP 503 [5]. Likely dependency outage. Restart only demo-db and verify both health probes."
		}
		actions = append(actions, item)
	}
	respond(w, 200, map[string]any{"approvals": actions})
}

// A decision takes no replacement operation or worker-controlled arguments.
func (a *authAPI) decide(outcome string) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		id, ok := agentID(w, r)
		if !ok {
			return
		}
		if r.ContentLength != 0 {
			var empty *struct{}
			if !decode(w, r, &empty) {
				return
			}
			if empty == nil {
				reject(w, 400)
				return
			}
		}
		ctx := r.Context()
		err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
			q := a.q.WithTx(tx)
			action, err := q.LockDecision(ctx, db.LockDecisionParams{ID: id, UserID: p.owner})
			if err != nil {
				return err
			}
			if action.Status != "pending" || action.JobStatus != "waiting_approval" || action.RunStatus != "waiting_approval" {
				return errApprovalConflict
			}
			if outcome == "approved" {
				if err := reviewAction(ctx, q, action); err != nil {
					return err
				}
			}
			n, err := q.DecideApproval(ctx, db.DecideApprovalParams{ID: id, Actor: p.owner, Decision: outcome})
			if err != nil {
				return err
			}
			if n != 1 {
				return errApprovalConflict
			}
			if err := auditRun(ctx, q, action.RunID, "operator", "approval."+outcome, map[string]any{"approval_id": id, "sequence": action.Sequence, "tool": action.ToolName}); err != nil {
				return err
			}
			return recordEvent(ctx, q, action.RunID, 0, "operator")
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			reject(w, 404)
		case errors.Is(err, errApprovalConflict):
			reject(w, 409)
		case err != nil:
			reject(w, 503)
		default:
			respond(w, 200, map[string]string{"decision": outcome})
		}
	}
}

func reviewAction(ctx context.Context, q *db.Queries, action db.LockDecisionRow) error {
	facts, err := q.PolicyFacts(ctx, db.PolicyFactsParams{ID: action.RunID, Name: action.ToolName})
	if errors.Is(err, pgx.ErrNoRows) {
		return errApprovalConflict
	}
	if err != nil {
		return err
	}
	history, err := q.ReadSteps(ctx, action.RunID)
	if err != nil {
		return err
	}
	in := toolRequest{Name: action.ToolName, Version: action.Version, Sequence: action.Sequence}
	if json.Unmarshal(action.Arguments, &in.Arguments) != nil {
		return errApprovalConflict
	}
	switch evaluatePolicy(in, facts, action.Budget, history).outcome {
	case allow, requireApproval:
		return nil
	default:
		return errApprovalConflict
	}
}

func expireApprovals(ctx context.Context, store database) error {
	return pgx.BeginFunc(ctx, store, func(tx pgx.Tx) error {
		q := db.New(tx)
		ids, err := q.ExpireApprovals(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := auditRun(ctx, q, id, "system", "approval.expired", map[string]any{}); err != nil {
				return err
			}
			if err := recordEvent(ctx, q, id, 0, "system"); err != nil {
				return err
			}
		}
		return nil
	})
}
