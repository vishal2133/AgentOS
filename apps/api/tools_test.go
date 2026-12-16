package main

import (
	"context"
	"database/sql"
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

func testTools(t *testing.T, ctx context.Context, pool *pgxpool.Pool, key string, owner pgtype.UUID, admin *sql.DB) {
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
	request("POST", base+"/runs", session, `{"task":"inspect","fallback":"groq"}`, 400)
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
	const startTurn = `{"worker_id":"tester","fencing_token":1,"sequence":1,"kind":"model_started","payload":{"usage":{"iterations":1,"retries":0,"input_tokens":0,"output_tokens":0,"reserved_unknown_tokens":100,"tool_calls":0}}}`
	request("POST", steps, worker, strings.Replace(startTurn, "100", "99999", 1), 409)
	request("POST", steps, worker, strings.Replace(startTurn, `"usage":`, `"provider":"groq","usage":`, 1), 409)
	request("POST", steps, worker, startTurn, 204)
	request("POST", strings.TrimSuffix(path, "/tools")+"/finish", worker, `{"worker_id":"tester","fencing_token":1,"outcome":"completed","result":{"answer":"fake"}}`, 409)
	t.Run("Audit", func(t *testing.T) {
		request("GET", "/v1/audit", key, "", 403)
		request("GET", "/v1/audit?before=-1", session, "", 400)
		request("GET", "/v1/audit?run_id=bad", session, "", 400)
		page := request("GET", "/v1/audit", session, "", 200).Body.String()
		for _, want := range []string{"policy.denied", "checkpoint.denied", "token_budget", "policy.replaced", "run.model_started", `"actor":"api_key"`} {
			if !strings.Contains(page, want) {
				t.Fatalf("audit missing %s", want)
			}
		}
		for _, sensitive := range []string{key, worker, session, "agentos-db", "elsewhere", "99999", "no_think", "payload", "reserved_unknown_tokens"} {
			if strings.Contains(page, sensitive) {
				t.Fatal("audit exposed sensitive data")
			}
		}
		var canModify bool
		if err := pool.QueryRow(ctx, "SELECT has_table_privilege(current_user,'audit_events','UPDATE, DELETE, TRUNCATE')").Scan(&canModify); err != nil || canModify {
			t.Fatal("audit permissions", err)
		}
	})
	const proposal = `{"worker_id":"tester","fencing_token":1,"sequence":2,"kind":"tools","payload":{"usage":{"iterations":1,"retries":0,"input_tokens":10,"output_tokens":5,"reserved_unknown_tokens":0,"tool_calls":0},"calls":[{"name":"check_health","arguments":{"service":"agentos-db"}}]}}`
	request("POST", steps, worker, proposal, 204)
	request("POST", steps, worker, proposal, 409)
	proposedArgs := strings.Replace(args, `"sequence":1`, `"sequence":3`, 1)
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
		t.Run("Policy", func(t *testing.T) {
			const gate = `{"allow":[],"require_approval":["check_health"]}`
			request("PUT", policy, key, gate, 403)
			for _, mode := range []string{"gated", "resumed_gate", "revoked"} {
				initial := allow
				if mode == "gated" {
					initial = gate
				}
				request("PUT", policy, session, initial, 204)
				request("PUT", policy, session, `{"allow":["check_health"],"require_approval":["check_health"]}`, 400)
				run := request("POST", base+"/runs", key, task, 202).Header().Get("Location")
				if mode == "gated" {
					request("PUT", policy, session, allow, 204)
				} else {
					probe("before_call")
					request("POST", run+"/resume", session, `{"sequence":2}`, 202)
					current := gate
					if mode == "revoked" {
						current = deny
					}
					request("PUT", policy, session, current, 204)
				}
				probe(mode)
				request("POST", run+"/resume", session, `{"sequence":2}`, 409)
				var status string
				var calls, pending int
				err := pool.QueryRow(ctx, `SELECT j.status,
				 (SELECT count(*) FROM tool_calls WHERE run_id=r.id),
				 (SELECT count(*) FROM pending_tool_actions WHERE run_id=r.id AND sequence=3
				 AND tool_name='check_health' AND version=1 AND arguments='{"service":"agentos-db"}')
				 FROM jobs j JOIN agent_runs r ON r.id=j.run_id WHERE r.id=$1 AND r.status=j.status AND j.lease_until IS NULL`,
					strings.TrimPrefix(run, "/v1/runs/")).Scan(&status, &calls, &pending)
				if err != nil || calls != 0 {
					t.Fatalf("%s: unexpected execution %d %v", mode, calls, err)
				}
				if mode == "revoked" {
					if status != "failed" || pending != 0 {
						t.Fatal("revoked grant accepted")
					}
				} else if status != "waiting_approval" || pending != 1 || !strings.Contains(request("GET", run+"/events", key, "", 200).Body.String(), "waiting_approval") {
					t.Fatalf("%s: %s pending=%d", mode, status, pending)
				}
			}
		})
		t.Run("Approvals", func(t *testing.T) {
			const gate = `{"allow":[],"require_approval":["check_health"]}`
			request("PUT", policy, session, gate, 204)
			request("GET", "/v1/approvals", key, "", 403)
			request("GET", "/v1/approvals?status=unknown", session, "", 400)
			var stranger pgtype.UUID
			if err := pool.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES('other@example.invalid','disabled') RETURNING id").Scan(&stranger); err != nil {
				t.Fatal(err)
			}
			other := secret("aos_s_")
			if _, err := q.StartSession(ctx, db.StartSessionParams{UserID: stranger, TokenHash: digest(other)}); err != nil {
				t.Fatal(err)
			}
			for _, mode := range []string{"approved", "denied", "expired", "approved_expired", "revoked"} {
				run := request("POST", base+"/runs", key, task, 202).Header().Get("Location")
				probe("gated")
				var page struct {
					Approvals []struct {
						ID        string
						RunID     string `json:"run_id"`
						Arguments map[string]string
					}
				}
				body := request("GET", "/v1/approvals?status=pending", session, "", 200).Body.Bytes()
				if err := json.Unmarshal(body, &page); err != nil {
					t.Fatal(err)
				}
				var id string
				for _, a := range page.Approvals {
					if run == "/v1/runs/"+a.RunID && a.Arguments["service"] == "agentos-db" {
						id = a.ID
					}
				}
				if id == "" {
					t.Fatal("action missing")
				}
				path := "/v1/approvals/" + id
				request("POST", path+"/approve", key, "", 403)
				request("POST", path+"/approve", other, "", 404)
				request("POST", path+"/approve", session, `{"arguments":{}}`, 400)
				if strings.Contains(request("GET", "/v1/approvals", other, "", 200).Body.String(), id) {
					t.Fatal("cross-owner leak")
				}
				expected := mode
				switch mode {
				case "approved":
					codes := make(chan int, 8)
					for range 8 {
						go func() { codes <- runRequest(router, "POST", path+"/approve", session, "", "{}").Code }()
					}
					wins := 0
					for range 8 {
						switch c := <-codes; c {
						case 200:
							wins++
						case 409:
						default:
							t.Fatalf("decision %d", c)
						}
					}
					if wins != 1 {
						t.Fatalf("approval wins %d", wins)
					}
					// Simulate a worker abandoning an approved operation before use.
					job := strings.TrimSuffix(claim(1), "/tools")
					var fence int64
					if err := pool.QueryRow(ctx, "SELECT fencing_token FROM jobs WHERE run_id=$1", strings.TrimPrefix(run, "/v1/runs/")).Scan(&fence); err != nil {
						t.Fatal(err)
					}
					receipt := fmt.Sprintf(`{"worker_id":"tester","fencing_token":%d,`, fence)
					request("POST", job+"/steps", worker, receipt+`"sequence":3,"kind":"final","payload":{"usage":{}}}`, 409)
					request("POST", job+"/finish", worker, receipt+`"outcome":"completed","result":{}}`, 409)
					request("POST", job+"/tools", worker, receipt+`"sequence":3,"name":"check_health","version":1,"arguments":{"service":"other"}}`, 400)
					if _, err := admin.ExecContext(ctx, "UPDATE jobs SET lease_until=now()-interval '1 second' WHERE run_id=$1", strings.TrimPrefix(run, "/v1/runs/")); err != nil {
						t.Fatal(err)
					}
					if err := recoverExpired(ctx, pool); err != nil {
						t.Fatal(err)
					}
					if _, err := admin.ExecContext(ctx, "UPDATE jobs SET available_at=now() WHERE run_id=$1", strings.TrimPrefix(run, "/v1/runs/")); err != nil {
						t.Fatal(err)
					}
					probe("approved")
					auditURL := "/v1/audit?run_id=" + strings.TrimPrefix(run, "/v1/runs/")
					log := request("GET", auditURL, session, "", 200).Body.String()
					if strings.Count(log, "approval.approved") != 1 || strings.Count(log, "policy.allowed") != 1 || !strings.Contains(log, id) {
						t.Fatal("missing approval audit trail")
					}
					if strings.Contains(request("GET", auditURL, other, "", 200).Body.String(), id) {
						t.Fatal("cross-owner audit leak")
					}
					expected = "consumed"
				case "denied":
					request("POST", path+"/deny", session, "", 200)
				case "expired", "approved_expired":
					if mode == "approved_expired" {
						request("POST", path+"/approve", session, "", 200)
					}
					if _, err := admin.ExecContext(ctx, "UPDATE pending_tool_actions SET expires_at=now()-interval '1 second' WHERE id=$1", id); err != nil {
						t.Fatal(err)
					}
					request("POST", path+"/approve", session, "", 409)
					request("POST", "/internal/jobs/claim", worker, `{"worker_id":"late"}`, 204)
					if err := expireApprovals(ctx, pool); err != nil {
						t.Fatal(err)
					}
					expected = "expired"
				case "revoked":
					request("PUT", policy, session, deny, 204)
					request("POST", path+"/approve", session, "", 409)
					request("PUT", policy, session, gate, 204)
					request("POST", path+"/approve", session, "", 200)
					request("PUT", policy, session, deny, 204)
					probe("revoked")
					expected = "approved"
				}
				request("POST", path+"/approve", session, "", 409)
				request("POST", path+"/deny", session, "", 409)
				var state, status string
				var count int
				err := pool.QueryRow(ctx, `SELECT p.status,r.status,(SELECT count(*) FROM tool_calls c WHERE c.run_id=r.id)
				FROM pending_tool_actions p JOIN agent_runs r ON p.run_id=r.id WHERE p.id=$1
				AND (p.status='expired' OR (p.decided_by=r.user_id AND p.decided_at IS NOT NULL))
				AND (p.status='consumed')=(p.consumed_at IS NOT NULL)`, id).Scan(&state, &status, &count)
				if err != nil || state != expected || (mode == "approved" && (count != 1 || status != "completed")) || (mode != "approved" && (count != 0 || status != "failed")) {
					t.Fatalf("%s: %s %s calls=%d err=%v", mode, state, status, count, err)
				}
			}
		})
	})
}
