package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testEngine(t *testing.T, ctx context.Context, pool *pgxpool.Pool, key string, owner pgtype.UUID) {
	token := fmt.Sprintf("%x", digest(secret("")))
	router := withWorkers(newRouter(nil, pool), pool, token)
	var beats atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r)
		if strings.HasSuffix(r.URL.Path, "/heartbeat") {
			beats.Add(1)
		}
	}))
	defer server.Close()
	port := strings.TrimPrefix(server.URL, "http://127.0.0.1:")
	agent, err := db.New(pool).CreateAgent(ctx, db.CreateAgentParams{
		UserID: owner, Name: "engine", Instructions: "Extract the requested service from the context. Give its name only.", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 2, MaxRetries: 1, TimeoutSeconds: 70, TokenBudget: 4096,
	})
	if err != nil {
		t.Fatal(err)
	}
	modes := []string{"mock", "limit", "heartbeat"}
	t.Run("HostedFallback", func(t *testing.T) {
		session := secret("aos_s_")
		if _, err := db.New(pool).StartSession(ctx, db.StartSessionParams{UserID: owner, TokenHash: digest(session)}); err != nil {
			t.Fatal(err)
		}
		path := "/v1/agents/" + agent.ID.String() + "/runs"
		rec := runRequest(router, "POST", path, session, "consent", `{"task":"payments","fallback":"groq"}`)
		if rec.Code != 202 {
			t.Fatal("fallback submission", rec.Code)
		}
		if runRequest(router, "POST", path, session, "consent", `{"task":"payments"}`).Code != 409 {
			t.Fatal("changed consent accepted")
		}
		url := rec.Header().Get("Location")
		for _, phase := range []string{"outage", "fallback"} {
			cmd := exec.CommandContext(ctx, os.Getenv("AGENTOS_TEST_PYTHON"), "-m", "tests.engine_probe", port, phase)
			cmd.Dir = "../worker"
			cmd.Env = []string{"PYTHONUTF8=1", "AGENTOS_WORKER_TOKEN=" + token}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v %s", phase, err, out)
			}
			if phase == "outage" {
				if _, err := pool.Exec(ctx, "UPDATE jobs SET available_at=now() WHERE run_id=$1 AND status='retry_wait'", strings.TrimPrefix(url, "/v1/runs/")); err != nil {
					t.Fatal(err)
				}
			}
		}
		if !strings.Contains(runRequest(router, "GET", url+"/result", key, "", "").Body.String(), "payments") {
			t.Fatal("missing hosted result")
		}
		audit := runRequest(router, "GET", "/v1/audit?run_id="+strings.TrimPrefix(url, "/v1/runs/"), session, "", "").Body.String()
		if !strings.Contains(audit, "fallback.authorized") || strings.Count(audit, `"provider":"groq"`) != 2 || strings.Count(audit, "provider.attempt") != 2 || !strings.Contains(audit, "provider.response") || !strings.Contains(audit, "latency_ms") {
			t.Fatal("missing provider audit")
		}
	})
	if os.Getenv("AGENTOS_TEST_MODEL") == "1" {
		modes = append(modes, "live")
	}
	for _, mode := range modes {
		beats.Store(0)
		rec := runRequest(router, "POST", "/v1/agents/"+agent.ID.String()+"/runs", key, "", `{"task":"Which service is affected?","context":{"service":"payments"}}`)
		if rec.Code != 202 {
			t.Fatal("submit failed")
		}
		url := rec.Header().Get("Location")
		args := []string{"-m", "tests.engine_probe", port, mode}
		if mode == "live" {
			args = []string{"-m", "gateway.run", "--port", port}
		}
		cmd := exec.CommandContext(ctx, os.Getenv("AGENTOS_TEST_PYTHON"), args...)
		cmd.Dir = "../worker"
		cmd.Env = []string{"PYTHONUTF8=1", "AGENTOS_WORKER_TOKEN=" + token}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s worker: %v %s", mode, err, out)
		}
		rec = runRequest(router, "GET", url+"/result", key, "", "")
		var data struct {
			Status string
			Result struct {
				Answer, Error string
				Usage         struct {
					Iterations int
					Input      int `json:"input_tokens"`
					Output     int `json:"output_tokens"`
				}
			}
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &data) != nil {
			t.Fatal("invalid receipt")
		}
		usage := data.Result.Usage
		if mode == "heartbeat" && beats.Load() == 0 {
			t.Fatal("worker did not renew its lease")
		}
		history := runRequest(router, "GET", url+"/events", key, "", "")
		if history.Code != 200 || !strings.Contains(history.Body.String(), `"kind":"`+data.Status+`"`) {
			t.Fatal("terminal event missing")
		}
		t.Logf("%s status=%s error=%s iterations=%d input=%d output=%d", mode, data.Status, data.Result.Error, usage.Iterations, usage.Input, usage.Output)
		if mode == "limit" {
			if data.Status != "failed" || data.Result.Error != "iteration_limit" || usage.Iterations != 2 {
				t.Fatal("missing failure evidence")
			}
		} else if data.Status != "completed" || !strings.Contains(strings.ToLower(data.Result.Answer), "payments") || usage.Input < 1 || usage.Output < 1 {
			t.Fatal("missing final answer or usage")
		}
	}
}
