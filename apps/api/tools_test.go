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
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testTools(t *testing.T, ctx context.Context, pool *pgxpool.Pool, key string, owner pgtype.UUID) {
	q := db.New(pool)
	session := secret("aos_s_")
	if _, err := q.StartSession(ctx, db.StartSessionParams{UserID: owner, TokenHash: digest(session)}); err != nil {
		t.Fatal(err)
	}
	worker := fmt.Sprintf("%x", digest(secret("")))
	router := withWorkers(newRouter(nil, pool), pool, worker)
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{UserID: owner, Name: "health", Instructions: "Check agentos-db using check_health. Report the observed status.", Provider: "ollama", Model: "qwen3:4b", MaxToolCalls: 1, MaxIterations: 2, MaxRetries: 1, TimeoutSeconds: 80, TokenBudget: 8192})
	if err != nil {
		t.Fatal(err)
	}
	base := "/v1/agents/" + agent.ID.String()
	request := func(method, path, token, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		rec := runRequest(router, method, path, token, "", body)
		if rec.Code != want {
			t.Fatalf("%s %s got %d want %d", method, path, rec.Code, want)
		}
		return rec
	}
	const allow = `{"allow":["check_health"]}`
	const deny = `{"allow":[]}`
	const task = `{"task":"Check the health of the agentos-db service using the available tool. /no_think"}`
	const args = `{"sequence":1,"worker_id":"tester","fencing_token":1,"name":"check_health","version":1,"arguments":{"service":"agentos-db"}}`
	policy := base + "/policies"
	toggle := "/v1/tools/check_health"
	request("GET", "/v1/tools", "", "", 401)
	catalog := request("GET", "/v1/tools", session, "", 200)
	if !strings.Contains(catalog.Body.String(), "agentos-db") {
		t.Fatal("missing schema")
	}
	request("PUT", policy, key, allow, 403)
	request("PATCH", toggle, key, `{"enabled":false}`, 403)
	claim := func(offered int) string {
		rec := request("POST", "/internal/jobs/claim", worker, `{"worker_id":"tester"}`, 200)
		var got struct {
			Job   struct{ ID string }
			Tools []json.RawMessage
		}
		if json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.Tools) != offered {
			t.Fatal("incorrect offered tools")
		}
		return "/internal/jobs/" + got.Job.ID + "/tools"
	}
	request("POST", base+"/runs", key, task, 202)
	request("PUT", policy, session, allow, 204)
	closeProbe := func(path string) {
		request("POST", strings.TrimSuffix(path, "/tools")+"/finish", worker, `{"worker_id":"tester","fencing_token":1,"outcome":"failed","result":{"error":"probe_end"}}`, 204)
	}
	denied := claim(0)
	request("POST", denied, worker, args, 403)
	closeProbe(denied)
	request("PUT", policy, session, `{"allow":["unknown"]}`, 400)
	request("POST", base+"/runs", key, task, 202)
	path := claim(1)
	request("POST", path, key, args, 401)
	request("POST", path, worker, strings.Replace(args, "agentos-db", "elsewhere", 1), 400)
	request("POST", path, worker, strings.Replace(args, `"service"`, `"extra":"x","service"`, 1), 400)
	request("POST", path, worker, strings.Replace(args, "check_health", "unknown", 1), 403)
	request("POST", path, worker, strings.Replace(args, "tester", "wrong", 1), 409)
	request("POST", path, worker, strings.Replace(args, `"version":1`, `"version":2`, 1), 403)
	request("PUT", policy, session, deny, 204)
	request("POST", path, worker, args, 403)
	request("PUT", policy, session, allow, 204)
	request("PATCH", toggle, session, `{"enabled":false}`, 204)
	request("POST", path, worker, args, 403)
	request("PATCH", toggle, session, `{"enabled":true}`, 204)
	request("POST", path, worker, args, 409)
	steps := strings.TrimSuffix(path, "/tools") + "/steps"
	const proposal = `{"worker_id":"tester","fencing_token":1,"sequence":1,"kind":"tools","payload":{"usage":{"iterations":1,"retries":0,"input_tokens":10,"output_tokens":5,"reserved_unknown_tokens":0,"tool_calls":0},"calls":[{"name":"check_health","arguments":{"service":"agentos-db"}}]}}`
	request("POST", steps, worker, proposal, 204)
	request("POST", steps, worker, proposal, 409)
	proposedArgs := strings.Replace(args, `"sequence":1`, `"sequence":2`, 1)
	codes := make(chan int, 8)
	for range 8 {
		go func() { codes <- runRequest(router, "POST", path, worker, "", proposedArgs).Code }()
	}
	success := 0
	for range 8 {
		switch code := <-codes; code {
		case 200:
			success++
		case 403:
		default:
			t.Fatalf("unexpected tool status %d", code)
		}
	}
	if success != 1 {
		t.Fatalf("%d successful calls for one slot", success)
	}
	closeProbe(path)
	server := httptest.NewServer(router)
	defer server.Close()
	modes := []string{"mock"}
	if os.Getenv("AGENTOS_TEST_MODEL") == "1" {
		modes = append(modes, "live")
	}
	for _, mode := range modes {
		url := request("POST", base+"/runs", key, task, 202).Header().Get("Location")
		port := strings.TrimPrefix(server.URL, "http://127.0.0.1:")
		argv := []string{"-m", "tests.tool_probe", port}
		if mode == "live" {
			argv = []string{"-m", "gateway.run", "--port", port}
		}
		cmd := exec.CommandContext(ctx, os.Getenv("AGENTOS_TEST_PYTHON"), argv...)
		cmd.Dir = "../worker"
		cmd.Env = []string{"PYTHONUTF8=1", "AGENTOS_WORKER_TOKEN=" + worker}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		result := request("GET", url+"/result", key, "", 200)
		t.Logf("%s synthetic result %s", mode, result.Body.String())
		var got struct {
			Status string
			Result struct {
				Answer string
				Usage  struct {
					Count int `json:"tool_calls"`
				}
			}
		}
		if json.Unmarshal(result.Body.Bytes(), &got) != nil || got.Status != "completed" || got.Result.Usage.Count != 1 || got.Result.Answer == "" {
			t.Fatal("missing tool outcome")
		}
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM tool_calls WHERE run_id=$1 AND result->>'status'='ok' AND tool_name='check_health'`, strings.TrimPrefix(url, "/v1/runs/")).Scan(&count); err != nil || count != 1 {
			t.Fatalf("stored results %d %v", count, err)
		}
	}
	t.Run("CheckpointResume", func(t *testing.T) {
		url := request("POST", base+"/runs", key, task, 202).Header().Get("Location")
		probe := func(mode string) {
			cmd := exec.CommandContext(ctx, os.Getenv("AGENTOS_TEST_PYTHON"), "-m", "tests.tool_probe", strings.TrimPrefix(server.URL, "http://127.0.0.1:"), mode)
			cmd.Dir = "../worker"
			cmd.Env = []string{"PYTHONUTF8=1", "AGENTOS_WORKER_TOKEN=" + worker}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s %v %s", mode, err, out)
			}
		}
		t.Run("ProviderRetry", func(t *testing.T) {
			probe("transient")
			if !strings.Contains(request("GET", url, key, "", 200).Body.String(), "retry_wait") {
				t.Fatal("retry not scheduled")
			}
			if _, err := pool.Exec(ctx, "UPDATE jobs SET available_at=now() WHERE run_id=$1", strings.TrimPrefix(url, "/v1/runs/")); err != nil {
				t.Fatal(err)
			}
			probe("retried")
			if !strings.Contains(request("GET", url+"/result", key, "", 200).Body.String(), "Recovered") {
				t.Fatal("retry failed")
			}
		})
		url = request("POST", base+"/runs", key, task, 202).Header().Get("Location")
		probe("interrupt")
		history := request("GET", url+"/steps", session, "", 200).Body.String()
		if strings.Contains(history, "payload") || strings.Contains(history, "agentos-db") || !strings.Contains(history, "tool_result") {
			t.Fatal(history)
		}
		request("POST", url+"/resume", key, `{"sequence":3}`, 403)
		request("POST", url+"/resume", session, `{"sequence":2}`, 409)
		request("POST", url+"/resume", session, `{"sequence":3}`, 202)
		request("POST", url+"/resume", session, `{"sequence":3}`, 409)
		probe("resume")
		request("POST", url+"/resume", session, `{"sequence":5}`, 202)
		probe("finish")
		request("POST", url+"/resume", session, `{"sequence":5}`, 409)
		if !strings.Contains(request("GET", url+"/result", key, "", 200).Body.String(), "Recovered") {
			t.Fatal("missing cached answer")
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM tool_calls WHERE run_id=$1", strings.TrimPrefix(url, "/v1/runs/")).Scan(&count); err != nil || count != 1 {
			t.Fatalf("tool calls %d %v", count, err)
		}
		t.Run("AutomaticReplay", func(t *testing.T) {
			url = request("POST", base+"/runs", key, task, 202).Header().Get("Location")
			id := strings.TrimPrefix(url, "/v1/runs/")
			for _, mode := range []string{"interrupt", "resume"} {
				probe(mode)
				if _, err := pool.Exec(ctx, "UPDATE jobs SET lease_until=now()-interval '1 second' WHERE run_id=$1", id); err != nil {
					t.Fatal(err)
				}
				if err := recoverExpired(ctx, pool); err != nil {
					t.Fatal(err)
				}
				if _, err := pool.Exec(ctx, "UPDATE jobs SET available_at=now() WHERE run_id=$1", id); err != nil {
					t.Fatal(err)
				}
			}
			probe("finish")
			if !strings.Contains(request("GET", url+"/result", key, "", 200).Body.String(), "Recovered") {
				t.Fatal("automatic replay failed")
			}
			verifyEvents(t, router, url, key)
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM tool_calls WHERE run_id=$1", id).Scan(&count); err != nil || count != 1 {
				t.Fatalf("tool calls %d %v", count, err)
			}
		})
	})
}
