package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var errStepConflict = errors.New("checkpoint conflict")

func stepViews(rows []db.ReadStepsRow, private bool) []map[string]any {
	views := make([]map[string]any, 0, len(rows))
	for _, s := range rows {
		item := map[string]any{"sequence": s.Sequence, "kind": s.Kind, "elapsed_ms": s.ElapsedMs, "created_at": s.CreatedAt}
		if private {
			item["payload"] = json.RawMessage(s.Payload)
		}
		views = append(views, item)
	}
	return views
}

func (a *authAPI) historyRun(w http.ResponseWriter, r *http.Request, p principal) (pgtype.UUID, bool) {
	id, ok := agentID(w, r)
	if !ok {
		return id, false
	}
	ctx := r.Context()
	if _, err := a.q.RunStatus(ctx, db.RunStatusParams{ID: id, UserID: p.owner}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			reject(w, 404)
		} else {
			reject(w, 503)
		}
		return id, false
	}
	return id, true
}

func (a *authAPI) steps(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := a.historyRun(w, r, p)
	if !ok {
		return
	}
	rows, err := a.q.ReadSteps(r.Context(), id)
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"steps": stepViews(rows, false)})
}

func appendStep(ctx context.Context, q *db.Queries, id pgtype.UUID, seq int32, kind string, data json.RawMessage) error {
	n, err := q.SaveStep(ctx, db.SaveStepParams{RunID: id, Seq: seq, Kind: kind, Payload: data})
	if err == nil && n != 1 {
		return errStepConflict
	}
	if err != nil {
		return err
	}
	return recordEvent(ctx, q, id, seq, "worker")
}

func (a *authAPI) checkpoint(w http.ResponseWriter, r *http.Request) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	var in struct {
		Worker   string          `json:"worker_id"`
		Fence    int64           `json:"fencing_token"`
		Sequence int32           `json:"sequence"`
		Kind     string          `json:"kind"`
		Payload  json.RawMessage `json:"payload"`
	}
	if !decodeBounded(w, r, &in, 32768) {
		return
	}
	var body map[string]json.RawMessage
	if !workerName.MatchString(in.Worker) || in.Fence < 1 || in.Sequence < 1 || in.Sequence > 64 || json.Unmarshal(in.Payload, &body) != nil || len(body["usage"]) == 0 {
		reject(w, 400)
		return
	}
	switch in.Kind {
	case "model_started", "incident_started", "retry", "revision", "tools", "final":
	default:
		reject(w, 400)
		return
	}
	ctx := r.Context()
	var denied bool
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		claim, err := q.LockToolClaim(ctx, db.LockToolClaimParams{ID: id, WorkerID: pgtype.Text{String: in.Worker, Valid: true}, FencingToken: in.Fence})
		if err != nil {
			return err
		}
		history, err := q.ReadSteps(ctx, claim.RunID)
		if err != nil {
			return err
		}
		if int(in.Sequence) != len(history)+1 {
			return errStepConflict
		}
		if reason := checkUsage(claim, history, in.Kind, in.Payload); reason != "" {
			denied = true
			return auditRun(ctx, q, claim.RunID, "worker", "checkpoint.denied", map[string]any{"reason": reason, "sequence": in.Sequence, "kind": in.Kind})
		}
		if (in.Kind == "incident_started" && claim.Instance == "") || (claim.Instance != "" && in.Kind != "incident_started" && in.Kind != "tools" && in.Kind != "final") {
			return errStepConflict
		}
		if in.Kind == "model_started" {
			provider := "ollama"
			if raw, ok := body["provider"]; ok {
				if string(raw) == "null" || json.Unmarshal(raw, &provider) != nil {
					return errStepConflict
				}
			}
			switch provider {
			case "ollama":
			case "groq":
				if claim.Fallback == "preferred" && claim.Budget == 0 && len(history) == 0 {
					break
				}
				if claim.Fallback != "groq" || claim.Budget != 0 || len(history) != 2 || history[0].Kind != "model_started" || history[1].Kind != "retry" {
					return errStepConflict
				}
				var retry struct {
					Reason string `json:"reason"`
				}
				if json.Unmarshal(history[1].Payload, &retry) != nil || (retry.Reason != "transient" && retry.Reason != "rate_limit") {
					return errStepConflict
				}
			default:
				return errStepConflict
			}
			if err := auditRun(ctx, q, claim.RunID, "worker", "provider.attempt", map[string]any{"provider": provider, "sequence": in.Sequence}); err != nil {
				return err
			}
		}
		if raw, present := body["latency_ms"]; present {
			var ms *float64
			if len(history) == 0 || history[len(history)-1].Kind != "model_started" || json.Unmarshal(raw, &ms) != nil || ms == nil || *ms < 0 || *ms > 180000 {
				return errStepConflict
			}
			if err := auditRun(ctx, q, claim.RunID, "worker", "provider.response", map[string]any{"sequence": in.Sequence, "latency_ms": *ms}); err != nil {
				return err
			}
			// Timing belongs to the audit record. FinishRun must still compare
			// the exact final checkpoint with the worker's result JSON.
			delete(body, "latency_ms")
			in.Payload, err = json.Marshal(body)
			if err != nil {
				return err
			}
		}
		return appendStep(ctx, q, claim.RunID, in.Sequence, in.Kind, in.Payload)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, errStepConflict), err == nil && denied:
		reject(w, 409)
	case err != nil:
		reject(w, 503)
	default:
		w.WriteHeader(204)
	}
}

func (a *authAPI) resume(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	var in struct {
		Sequence int32 `json:"sequence"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Sequence < 1 || in.Sequence > 64 {
		reject(w, 400)
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		if _, err := q.LockResume(ctx, db.LockResumeParams{RunID: id, UserID: p.owner}); err != nil {
			return err
		}
		n, err := q.ResumeJob(ctx, db.ResumeJobParams{RunID: id, Seq: in.Sequence})
		if err != nil {
			return err
		}
		if n != 1 {
			return errStepConflict
		}
		n, err = q.ResumeRun(ctx, db.ResumeRunParams{ID: id, UserID: p.owner})
		if err == nil && n != 1 {
			return errStepConflict
		}
		if err != nil {
			return err
		}
		return recordEvent(ctx, q, id, 0, "operator")
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		reject(w, 404)
	case errors.Is(err, errStepConflict):
		reject(w, 409)
	case err != nil:
		reject(w, 503)
	default:
		respond(w, 202, map[string]string{"status": "queued"})
	}
}
