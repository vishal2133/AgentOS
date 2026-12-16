package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"agentos.local/api/internal/db"
	"agentos.local/api/internal/demo"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRestrictedLab(t *testing.T) {
	for name, h := range registry {
		if !h.lab {
			continue
		}
		for _, args := range []map[string]string{
			{"service": "agentos-db"}, {"service": "http://localhost"}, {"service": "demo-db", "command": "anything"},
		} {
			if h.valid(args) {
				t.Fatalf("unsafe %s", name)
			}
		}
	}
	if !registry[demo.Restart].mandatory || restartJustified(nil) {
		t.Fatal("restart must require evidence and approval")
	}
}

func testIncident(t *testing.T, ctx context.Context, pool *pgxpool.Pool, key string, owner pgtype.UUID) {
	if demoInstance() == "" {
		t.Fatal("missing isolated lab key")
	}
	worker := fmt.Sprintf("%x", digest(secret("")))
	session := secret("aos_s_")
	if _, err := db.New(pool).StartSession(ctx, db.StartSessionParams{UserID: owner, TokenHash: digest(session)}); err != nil {
		t.Fatal(err)
	}
	router := withWorkers(newRouter(nil, pool), pool, worker)
	server := httptest.NewServer(router)
	defer server.Close()
	request := func(method, path, token, body string, want int) string {
		t.Helper()
		rec := runRequest(router, method, path, token, "", body)
		if rec.Code != want {
			t.Fatalf("%s %s got %d want %d", method, path, rec.Code, want)
		}
		return rec.Body.String()
	}
	batch := func() {
		t.Helper()
		cmd := exec.CommandContext(ctx, os.Getenv("AGENTOS_TEST_PYTHON"), "-m", "gateway.run", "--port", strings.TrimPrefix(server.URL, "http://127.0.0.1:"))
		cmd.Dir = "../worker"
		cmd.Env = []string{"PYTHONUTF8=1", "AGENTOS_WORKER_TOKEN=" + worker}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	var agent struct{ ID string }
	body := request("POST", "/v1/agents", session, `{"name":"incident-test","instructions":"Investigate the demo","limits":{"max_iterations":6,"max_tool_calls":8,"timeout_seconds":90,"token_budget":8192}}`, 201)
	if json.Unmarshal([]byte(body), &agent) != nil || agent.ID == "" {
		t.Fatal(body)
	}
	base := "/v1/agents/" + agent.ID
	request("PUT", base+"/policies", session, `{"allow":["restart_test_container"]}`, 400)
	request("PUT", base+"/policies", session, `{"allow":["get_container_status","check_service_health","get_application_logs","get_resource_metrics","check_dependency_health"],"require_approval":["restart_test_container"]}`, 204)
	const input = `{"task":"Investigate HTTP 500","workflow":"incident"}`
	request("POST", base+"/runs", key, input, 403)
	request("POST", base+"/runs", session, `{"task":"inspect","workflow":"incident","instance":"forged"}`, 400)
	request("POST", base+"/runs", session, `{"task":"inspect","workflow":"incident","fallback":"groq"}`, 400)
	for _, mode := range []string{"deny", "approve", "healthy"} {
		var run struct {
			ID string `json:"run_id"`
		}
		if json.Unmarshal([]byte(request("POST", base+"/runs", session, input, 202)), &run) != nil {
			t.Fatal("receipt")
		}
		batch()
		url := "/v1/runs/" + run.ID + "/result"
		result := request("GET", url, key, "", 200)
		if mode == "healthy" {
			if !strings.Contains(result, "Both probes are healthy") {
				t.Fatal(result)
			}
			continue
		}
		if !strings.Contains(result, "waiting_approval") {
			t.Fatal(result)
		}
		var page struct {
			Approvals []struct {
				ID       string
				Run      string `json:"run_id"`
				Evidence string
			}
		}
		if json.Unmarshal([]byte(request("GET", "/v1/approvals?status=pending", session, "", 200)), &page) != nil {
			t.Fatal("approval page")
		}
		var id string
		for _, a := range page.Approvals {
			if a.Run == run.ID && strings.Contains(a.Evidence, "HTTP 503") {
				id = a.ID
			}
		}
		if id == "" {
			t.Fatal("missing incident approval")
		}
		decision := "/v1/approvals/" + id + "/" + mode
		request("POST", decision, session, "", 200)
		request("POST", decision, session, "", 409)
		if mode == "approve" {
			batch()
		}
		result = request("GET", url, key, "", 200)
		stream := "/v1/runs/" + run.ID + "/stream"
		request("GET", stream+"?after=-1", key, "", 400)
		replay := request("GET", stream+"?after=1", key, "", 200)
		if !strings.HasPrefix(replay, ": subscribed\n\nid: 2\nevent: execution\n") || strings.Contains(replay, "payload") || !strings.Contains(replay, "\"kind\":\"waiting_approval\"") {
			t.Fatal("missing or unsafe event replay")
		}
		var calls, restarts int
		if err := pool.QueryRow(ctx, "SELECT count(*),count(*) FILTER(WHERE tool_name='restart_test_container') FROM tool_calls WHERE run_id=$1", run.ID).Scan(&calls, &restarts); err != nil {
			t.Fatal(err)
		}
		if mode == "deny" {
			if calls != 5 || restarts != 0 || !strings.Contains(result, "approval_denied") {
				t.Fatal(result)
			}
		} else {
			t.Log(result)
			if calls != 8 || restarts != 1 || !strings.Contains(result, "Recovery verified") || !strings.Contains(result, "accepted") || strings.Contains(result, "Memory: unknown") {
				t.Fatal("incident evidence missing")
			}
		}
	}
}
