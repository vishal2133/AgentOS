package main

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"agentos.local/api/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func validScopes(scopes []string) bool {
	seen := map[string]bool{}
	for _, s := range scopes {
		if seen[s] {
			return false
		}
		switch s {
		case "identity:read", "keys:read", "agents:read", "agents:write", "runs:submit", "runs:read", "runs:result", "tools:read":
			seen[s] = true
		default:
			return false
		}
	}
	// Mutation responses include the complete configuration.
	return len(seen) > 0 && (!seen["agents:write"] || seen["agents:read"])
}

func (a *authAPI) issue(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		Name   string
		Scopes []string
	}
	if !decode(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 || !validScopes(in.Scopes) {
		reject(w, 400)
		return
	}
	key := secret("aos_k_")
	meta, err := a.q.IssueKey(r.Context(), db.IssueKeyParams{UserID: p.owner, Name: name, Scopes: in.Scopes, KeyHash: digest(key)})
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 201, map[string]any{"key": key, "metadata": meta})
}

func (a *authAPI) list(w http.ResponseWriter, r *http.Request, p principal) {
	keys, err := a.q.ListKeys(r.Context(), p.owner)
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"keys": keys})
}

func (a *authAPI) revoke(w http.ResponseWriter, r *http.Request, p principal) {
	var id pgtype.UUID
	if id.Scan(chi.URLParam(r, "id")) != nil {
		reject(w, 400)
		return
	}
	n, err := a.q.RevokeKey(r.Context(), db.RevokeKeyParams{ID: id, UserID: p.owner})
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
