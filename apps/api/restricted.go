package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"agentos.local/api/internal/db"
	"agentos.local/api/internal/demo"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// New management routes stay private by default.
func (a *authAPI) restrictedRoutes(r chi.Router) {
	r.Post("/auth/login", a.login)
	r.Post("/auth/logout", a.protect("", a.logout))
	r.Post("/demo/run", a.protect("", a.demoRun))
	r.Get("/dashboard", a.protect("", a.dashboard))
	r.Get("/approvals", a.protect("", a.approvals))
	r.Post("/approvals/{id}/approve", a.protect("", a.decide("approved")))
	r.Post("/approvals/{id}/deny", a.protect("", a.decide("denied")))
	r.Get("/runs/{id}/result", a.protect("", a.runResult))
	r.Get("/runs/{id}/events", a.protect("", a.events))
	r.Get("/runs/{id}/stream", a.protect("", a.stream(false)))
}

var errDemoUsed = errors.New("demo quota exhausted")

func (a *authAPI) demoRun(w http.ResponseWriter, r *http.Request, p principal) {
	if r.ContentLength != 0 || r.URL.RawQuery != "" {
		reject(w, 400)
		return
	}
	in := runInput{Workflow: "incident", Instance: demoInstance(), Task: "Investigate the synthetic HTTP 500", Context: map[string]json.RawMessage{}}
	if in.Instance == "" {
		reject(w, 503)
		return
	}
	input, err := json.Marshal(in)
	if err != nil {
		reject(w, 500)
		return
	}
	ctx := r.Context()
	var run db.InsertRunRow
	err = pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		q := db.New(tx)
		// The unique active agent name is a one-use reservation per operator.
		// Demo routes cannot edit or archive this row. Rollback releases the quota.
		agent, err := q.CreateAgent(ctx, db.CreateAgentParams{UserID: p.owner, Name: "Incident rehearsal", Instructions: "Inspect only the demo services.", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 4, MaxToolCalls: 8, MaxRetries: 0, TimeoutSeconds: 90, TokenBudget: 8192})
		if errors.Is(err, pgx.ErrNoRows) {
			return errDemoUsed
		}
		if err != nil {
			return err
		}
		for _, name := range []string{"get_container_status", "check_service_health", "get_application_logs", "get_resource_metrics", "check_dependency_health", demo.Restart} {
			n, err := q.AllowTool(ctx, db.AllowToolParams{AgentID: agent.ID, Name: name, Gate: name == demo.Restart, ExpectedVersion: 1})
			if err != nil {
				return err
			}
			if n != 1 {
				return errToolDenied
			}
		}
		if err := auditSecurity(ctx, q, p, "demo.provisioned", map[string]any{"agent_id": agent.ID}); err != nil {
			return err
		}
		run, err = enqueueRun(ctx, q, p.actor(), in, db.InsertRunParams{UserID: p.owner, AgentID: agent.ID, Input: input})
		return err
	})
	if errors.Is(err, errDemoUsed) {
		reject(w, 429)
		return
	}
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 202, map[string]any{"run_id": run.ID, "status": run.Status})
}
