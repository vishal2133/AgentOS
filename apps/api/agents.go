package main

import (
	"errors"
	"net/http"
	"strconv"

	"agentos.local/api/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func agentView(row db.Agent) map[string]any {
	view := map[string]any{
		"id": row.ID, "name": row.Name, "instructions": row.Instructions,
		"model_config": map[string]string{"provider": row.Provider, "model": row.Model},
		"limits": map[string]int32{"max_iterations": row.MaxIterations, "max_tool_calls": row.MaxToolCalls,
			"timeout_seconds": row.TimeoutSeconds, "token_budget": row.TokenBudget, "max_retries": row.MaxRetries},
		"created_at": row.CreatedAt, "updated_at": row.UpdatedAt,
	}
	if profile := profileFor(row.Name); profile.Route != "" {
		view["profile"] = profile
	}
	return view
}

func agentID(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if id.Scan(chi.URLParam(r, "id")) != nil {
		reject(w, 400)
		return id, false
	}
	return id, true
}

func agentResult(w http.ResponseWriter, row db.Agent, err error, status int) {
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		if status == 201 {
			w.Header().Set("Location", "/v1/agents/"+row.ID.String())
		}
		respond(w, status, agentView(row))
	case errors.Is(err, pgx.ErrNoRows):
		if status == 201 {
			reject(w, 409)
		} else {
			reject(w, 404)
		}
	case errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "agents_active_name":
		reject(w, 409)
	default:
		reject(w, 503)
	}
}

func readAgent(w http.ResponseWriter, r *http.Request, create bool) (agentInput, bool) {
	var in agentInput
	if !decode(w, r, &in) {
		return in, false
	}
	if !in.valid(create) {
		reject(w, 400)
		return in, false
	}
	return in, true
}

func (a *authAPI) createAgent(w http.ResponseWriter, r *http.Request, p principal) {
	in, ok := readAgent(w, r, true)
	if !ok {
		return
	}
	var row db.Agent
	err := a.change(r.Context(), p, "agent.created", func(q *db.Queries) (map[string]any, error) {
		var err error
		row, err = q.CreateAgent(r.Context(), in.create(p.owner))
		return map[string]any{"agent_id": row.ID}, err
	})
	agentResult(w, row, err, 201)
}

func (a *authAPI) getAgent(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	row, err := a.q.GetAgent(r.Context(), db.GetAgentParams{ID: id, UserID: p.owner})
	agentResult(w, row, err, 200)
}

func (a *authAPI) updateAgent(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	in, ok := readAgent(w, r, false)
	if !ok {
		return
	}
	var row db.Agent
	err := a.change(r.Context(), p, "agent.updated", func(q *db.Queries) (map[string]any, error) {
		var err error
		row, err = q.UpdateAgent(r.Context(), in.patch(p.owner, id))
		return map[string]any{"agent_id": id}, err
	})
	agentResult(w, row, err, 200)
}

func (a *authAPI) archiveAgent(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	var count int64
	err := a.change(r.Context(), p, "agent.archived", func(q *db.Queries) (map[string]any, error) {
		var err error
		count, err = q.ArchiveAgent(r.Context(), db.ArchiveAgentParams{ID: id, UserID: p.owner})
		if count == 0 {
			return nil, err
		}
		return map[string]any{"agent_id": id}, err
	})
	if err != nil {
		reject(w, 503)
		return
	}
	if count == 0 {
		reject(w, 404)
		return
	}
	w.WriteHeader(204)
}

func (a *authAPI) listAgents(w http.ResponseWriter, r *http.Request, p principal) {
	query := r.URL.Query()
	args := db.ListAgentsParams{UserID: p.owner, Limit: 25}
	for key, values := range query {
		n, err := strconv.ParseInt(values[0], 10, 32)
		if err != nil || len(values) != 1 || n < 0 {
			reject(w, 400)
			return
		}
		switch {
		case key == "limit" && n >= 1 && n <= 100:
			args.Limit = int32(n)
		case key == "offset":
			args.Offset = int32(n)
		default:
			reject(w, 400)
			return
		}
	}
	rows, err := a.q.ListAgents(r.Context(), args)
	if err != nil {
		reject(w, 503)
		return
	}
	agents := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		agents = append(agents, agentView(row))
	}
	respond(w, 200, map[string]any{"agents": agents})
}
