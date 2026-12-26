package main

import (
	"agentos.local/api/internal/db"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"net/http"
	"strings"
)

type passage struct {
	Location string `json:"location"`
	Text     string `json:"text"`
}

func splitKnowledge(doc attachment) []passage {
	var out []passage
	for i, page := range doc.Pages {
		chars := []rune(page)
		line := 1
		for start := 0; start < len(chars); {
			end := min(start+600, len(chars))
			if end < len(chars) {
				for j := end; j > start+400; j-- {
					if chars[j-1] == '\n' || chars[j-1] == ' ' {
						end = j
						break
					}
				}
			}
			part := string(chars[start:end])
			location := fmt.Sprintf("line %d", line)
			if strings.HasSuffix(strings.ToLower(doc.Name), ".pdf") {
				location = fmt.Sprintf("p.%d", i+1)
			}
			if strings.TrimSpace(part) != "" {
				out = append(out, passage{location, part})
			}
			line += strings.Count(part, "\n")
			start = end
		}
	}
	return out
}

func (a *authAPI) knowledge(w http.ResponseWriter, r *http.Request, p principal) {
	agent, ok := agentID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var in struct {
		Documents []attachment
		Remove    string
	}
	var remove pgtype.UUID
	if r.Method == "POST" {
		if !decodeBounded(w, r, &in, 1024*1024) {
			return
		}
		if !validAttachments(in.Documents) || (len(in.Documents) > 0) == (in.Remove != "") || (in.Remove != "" && (remove.Scan(in.Remove) != nil || !remove.Valid)) {
			reject(w, 400)
			return
		}
	}
	var items json.RawMessage
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		var locked pgtype.UUID
		if err := tx.QueryRow(ctx, "SELECT id FROM agents WHERE user_id=$1 AND id=$2 AND archived_at IS NULL FOR UPDATE", p.owner, agent).Scan(&locked); err != nil {
			return err
		}
		if r.Method == "POST" {
			kind := "knowledge.add"
			if remove.Valid {
				kind = "knowledge.remove"
				tag, err := tx.Exec(ctx, "DELETE FROM agent_knowledge WHERE agent_id=$1 AND id=$2", agent, remove)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 1 {
					return pgx.ErrNoRows
				}
			} else {
				var count int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM agent_knowledge WHERE agent_id=$1", agent).Scan(&count); err != nil {
					return err
				}
				if count+len(in.Documents) > 20 {
					return errKeyConflict
				}
				for _, doc := range in.Documents {
					chunks, _ := json.Marshal(splitKnowledge(doc))
					tag, err := tx.Exec(ctx, "INSERT INTO agent_knowledge(agent_id,name,chunks) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", agent, doc.Name, chunks)
					if err != nil {
						return err
					}
					if tag.RowsAffected() != 1 {
						return errKeyConflict
					}
				}
			}
			if err := auditSecurity(ctx, db.New(tx), p, kind, map[string]any{"agent_id": agent.String(), "added": len(in.Documents)}); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('id',id,'name',name,'parts',jsonb_array_length(chunks)) ORDER BY name),'[]') FROM agent_knowledge WHERE agent_id=$1`, agent).Scan(&items)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		reject(w, 404)
		return
	}
	if errors.Is(err, errKeyConflict) {
		reject(w, 409)
		return
	}
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"items": items})
}

// The caller holds the owner-checked agent row lock. Freeze evidence for retries and citation review.
func searchKnowledge(ctx context.Context, tx pgx.Tx, agent pgtype.UUID, task string) (json.RawMessage, error) {
	var evidence json.RawMessage
	err := tx.QueryRow(ctx, `WITH terms AS (
 SELECT to_tsquery('english',string_agg(quote_literal(term),' | ')) q
 FROM (SELECT unnest(tsvector_to_array(to_tsvector('english',left($2,1200)))) term LIMIT 48) t
 ), ranked AS (
 SELECT name,part,n,coalesce(ts_rank(to_tsvector('english',name||' '||(part->>'text')),q),0) score
 FROM agent_knowledge CROSS JOIN terms CROSS JOIN LATERAL jsonb_array_elements(chunks) WITH ORDINALITY AS c(part,n)
 WHERE agent_id=$1
 ), candidates AS (
 SELECT *,row_number() OVER(PARTITION BY name ORDER BY score DESC,n) priority FROM ranked
 ORDER BY score DESC,priority,name LIMIT 24
 )
 SELECT jsonb_agg(part||jsonb_build_object('name',name,'score',score) ORDER BY score DESC,priority,name) FROM candidates`, agent, task).Scan(&evidence)
	return evidence, err
}
