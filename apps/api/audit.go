package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (a *authAPI) change(ctx context.Context, p principal, kind string, apply func(*db.Queries) (map[string]any, error)) error {
	return pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		fields, err := apply(q)
		if err != nil || fields == nil {
			return err
		}
		return auditSecurity(ctx, q, p, kind, fields)
	})
}

func (p principal) actor() string {
	if p.sessionHash != nil {
		return "operator"
	}
	return "api_key"
}

// Only pass server-selected fields. Never log a request, result or checkpoint body.
func auditRun(ctx context.Context, q *db.Queries, run pgtype.UUID, actor, kind string, fields map[string]any) error {
	data, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	n, err := q.AuditRun(ctx, db.AuditRunParams{RunID: run, Actor: actor, EventType: kind, Metadata: data})
	if err == nil && n != 1 {
		return errors.New("audit write failed")
	}
	return err
}

func auditSecurity(ctx context.Context, q *db.Queries, p principal, kind string, fields map[string]any) error {
	data, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return q.AuditSecurity(ctx, db.AuditSecurityParams{UserID: p.owner, Actor: p.actor(), EventType: kind, Metadata: data})
}

func (a *authAPI) audit(w http.ResponseWriter, r *http.Request, p principal) {
	query := r.URL.Query()
	params := db.ReadAuditParams{UserID: p.owner}
	if query.Has("run_id") && params.RunFilter.Scan(query.Get("run_id")) != nil {
		reject(w, 400)
		return
	}
	if query.Has("before") {
		id, err := strconv.ParseInt(query.Get("before"), 10, 64)
		if err != nil || id < 1 {
			reject(w, 400)
			return
		}
		params.BeforeID = id
	}
	rows, err := a.q.ReadAudit(r.Context(), params)
	if err != nil {
		reject(w, 503)
		return
	}
	type view struct {
		db.ReadAuditRow
		Metadata json.RawMessage `json:"metadata"`
	}
	events := make([]view, 0, len(rows))
	for _, row := range rows {
		events = append(events, view{row, row.Metadata})
	}
	respond(w, 200, map[string]any{"events": events})
}
