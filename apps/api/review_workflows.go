package main

import (
	"agentos.local/api/internal/db"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"net/http"
	"strings"
	"unicode"
)

func validWorkflowID(s string) bool {
	var id pgtype.UUID
	return id.Scan(s) == nil && id.Valid && id.String() == s
}

func (a *authAPI) reviewWorkflows(w http.ResponseWriter, r *http.Request, p principal) {
	lead, ok := agentID(w, r)
	if !ok {
		return
	}
	var in struct{ Name, Author, Reviewer, Remove string }
	if r.Method == "POST" {
		if !decodeBounded(w, r, &in, 2048) {
			return
		}
		in.Name = strings.TrimSpace(in.Name)
		if in.Remove != "" {
			if !validWorkflowID(in.Remove) || in.Name+in.Author+in.Reviewer != "" {
				reject(w, 400)
				return
			}
		} else if in.Name == "" || len(in.Name) > 80 || strings.IndexFunc(in.Name, unicode.IsControl) >= 0 || !validWorkflowID(in.Author) || !validWorkflowID(in.Reviewer) || in.Author == in.Reviewer || lead.String() == in.Author || lead.String() == in.Reviewer {
			reject(w, 400)
			return
		}
	}
	ctx := r.Context()
	var items json.RawMessage
	var created string
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		var iterations int
		if err := tx.QueryRow(ctx, "SELECT max_iterations FROM agents WHERE id=$1 AND user_id=$2 AND archived_at IS NULL FOR UPDATE", lead, p.owner).Scan(&iterations); err != nil {
			return err
		}
		if r.Method == "POST" {
			kind := "workflow.create"
			id := in.Remove
			if in.Remove != "" {
				kind = "workflow.remove"
				tag, err := tx.Exec(ctx, "DELETE FROM review_workflows WHERE lead=$1 AND id=$2", lead, in.Remove)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 1 {
					return pgx.ErrNoRows
				}
			} else {
				var count int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM agents WHERE user_id=$1 AND id IN ($2,$3) AND archived_at IS NULL", p.owner, in.Author, in.Reviewer).Scan(&count); err != nil {
					return err
				}
				if count != 2 {
					return pgx.ErrNoRows
				}
				if iterations < 3 {
					return errKeyConflict
				}
				err := tx.QueryRow(ctx, `INSERT INTO review_workflows(lead,author,reviewer,name)
 SELECT $1,$2,$3,$4 WHERE (SELECT count(*) FROM review_workflows WHERE lead=$1)<20
 ON CONFLICT DO NOTHING RETURNING id::text`, lead, in.Author, in.Reviewer, in.Name).Scan(&created)
				if errors.Is(err, pgx.ErrNoRows) {
					return errKeyConflict
				}
				if err != nil {
					return err
				}
				id = created
			}
			if err := auditSecurity(ctx, db.New(tx), p, kind, map[string]any{"agent_id": lead.String(), "workflow_id": id}); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'name',name,'author',author,'reviewer',reviewer) ORDER BY name),'[]') FROM review_workflows WHERE lead=$1`, lead).Scan(&items)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		reject(w, 404)
	case errors.Is(err, errKeyConflict):
		reject(w, 409)
	case err != nil:
		reject(w, 503)
	default:
		respond(w, 200, map[string]any{"items": items, "created": created})
	}
}
