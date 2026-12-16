package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (a *authAPI) heartbeat(w http.ResponseWriter, r *http.Request) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	var in struct {
		Worker string `json:"worker_id"`
		Fence  int64  `json:"fencing_token"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !workerName.MatchString(in.Worker) || in.Fence < 1 {
		reject(w, 400)
		return
	}
	n, err := a.q.Heartbeat(r.Context(), db.HeartbeatParams{ID: id, WorkerID: pgtype.Text{String: in.Worker, Valid: true}, FencingToken: in.Fence})
	switch {
	case err != nil:
		reject(w, 503)
	case n != 1:
		reject(w, 409)
	default:
		w.WriteHeader(204)
	}
}

func recoverLocked(ctx context.Context, q *db.Queries, id pgtype.UUID, reason string) error {
	run, err := q.RecoverJob(ctx, db.RecoverJobParams{JobID: id, Reason: reason})
	if err != nil {
		return err
	}
	actor := "worker"
	if reason == "lease_expired" {
		actor = "system"
	}
	if err := auditRun(ctx, q, run, actor, "job.recovery", map[string]any{"reason": reason}); err != nil {
		return err
	}
	return recordEvent(ctx, q, run, 0, actor)
}

func recoverExpired(ctx context.Context, store database) error {
	return pgx.BeginFunc(ctx, store, func(tx pgx.Tx) error {
		q := db.New(tx)
		ids, err := q.LockExpired(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := recoverLocked(ctx, q, id, "lease_expired"); err != nil {
				return err
			}
		}
		return nil
	})
}

func watchLeases(ctx context.Context, store database, workers bool) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		sweep, cancel := context.WithTimeout(ctx, 4*time.Second)
		if err := expireApprovals(sweep, store); err != nil && ctx.Err() == nil {
			log.Print("Approval expiry failed. Retrying next sweep.")
		}
		var err error
		if workers {
			err = recoverExpired(sweep, store)
		}
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Print("Lease recovery failed. Retrying next sweep.")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
