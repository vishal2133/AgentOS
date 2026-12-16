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

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWorkerRoutesDisabled(t *testing.T) {
	r := withWorkers(newRouter(nil, nil), nil, "")
	if runRequest(r, "POST", "/internal/jobs/claim", "", "", "{}").Code != 404 {
		t.Fatal("worker routes enabled without credential")
	}
}

func testClaims(t *testing.T, ctx context.Context, pool *pgxpool.Pool, admin *sql.DB, key, agent string) {
	token := fmt.Sprintf("%x", digest(secret("")))
	router := withWorkers(newRouter(nil, pool), pool, token)
	const path = "/internal/jobs/claim"
	const body = `{"worker_id":"slot1"}`
	for _, bad := range []string{"", key} {
		if runRequest(router, "POST", path, bad, "", body).Code != 401 {
			t.Fatal("invalid worker credential accepted")
		}
	}
	if runRequest(router, "GET", "/health", "", "", "").Code != 200 {
		t.Fatal("public routing")
	}
	lock, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(context.Background())
	var locked string
	if err := lock.QueryRow(ctx, "SELECT id::text FROM jobs FOR UPDATE").Scan(&locked); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		rec := runRequest(router, "POST", "/v1/agents/"+agent+"/runs", key, "", `{"task":"probe"}`)
		if rec.Code != 202 {
			t.Fatalf("submit: %d", rec.Code)
		}
	}
	if _, err := admin.ExecContext(ctx, `UPDATE jobs SET available_at=now()+interval '1 hour'
WHERE id=(SELECT id FROM jobs WHERE id<>$1 ORDER BY available_at DESC LIMIT 1)`, locked); err != nil {
		t.Fatal(err)
	}

	// One row stays locked and another is scheduled in the future. The remaining
	// four must run concurrently, without sharing the API's database credentials.
	server := httptest.NewServer(router)
	defer server.Close()
	python := os.Getenv("AGENTOS_TEST_PYTHON")
	cmd := exec.CommandContext(ctx, python, "-m", "tests.worker_probe", strings.TrimPrefix(server.URL, "http://127.0.0.1:"))
	cmd.Dir = "../worker"
	cmd.Env = []string{"PYTHONUTF8=1"}
	cmd.Stdin = strings.NewReader(token)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worker integration: %v %s", err, output)
	}
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var completed int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM jobs j JOIN agent_runs r ON j.run_id=r.id
WHERE j.status='completed' AND r.status='completed' AND j.attempts=1
AND r.result->>'answer'='processed' AND r.completed_at IS NOT NULL`).Scan(&completed); err != nil || completed != 4 {
		t.Fatalf("completed=%d: %v", completed, err)
	}

	results := make(chan *httptest.ResponseRecorder, 16)
	start := make(chan struct{})
	for range 16 {
		go func() {
			<-start
			results <- runRequest(router, "POST", path, token, "", body)
		}()
	}
	close(start)
	wins := 0
	for range 16 {
		rec := <-results
		if rec.Code == 204 {
			continue
		}
		var got struct {
			Job struct {
				ID    string
				Fence int `json:"fencing_token"`
			}
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Job.ID != locked || got.Job.Fence != 1 {
			t.Fatalf("unexpected claim %d", rec.Code)
		}
		wins++
	}
	if wins != 1 {
		t.Fatalf("claims=%d", wins)
	}
	finish := func(worker string, fence int, want int) {
		t.Helper()
		payload := fmt.Sprintf(`{"worker_id":"%s","fencing_token":%d,"outcome":"failed","result":{"error":"test"}}`, worker, fence)
		if rec := runRequest(router, "POST", "/internal/jobs/"+locked+"/finish", token, "", payload); rec.Code != want {
			t.Fatalf("finish %d want %d", rec.Code, want)
		}
	}
	finish("wrong", 1, 409)
	finish("slot1", 2, 409)
	finish("slot1", 1, 204)
	finish("slot1", 1, 409)
	if _, err := admin.ExecContext(ctx, "UPDATE jobs SET available_at=now() WHERE status='queued'"); err != nil {
		t.Fatal(err)
	}
	rec := runRequest(router, "POST", path, token, "", body)
	var last struct{ Job struct{ ID string } }
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &last) != nil {
		t.Fatal("scheduled claim")
	}
	locked = last.Job.ID
	heartbeat := func(fence, want int) {
		t.Helper()
		data := fmt.Sprintf(`{"worker_id":"slot1","fencing_token":%d}`, fence)
		rec := runRequest(router, "POST", "/internal/jobs/"+locked+"/heartbeat", token, "", data)
		if rec.Code != want {
			t.Fatalf("heartbeat %d want %d", rec.Code, want)
		}
	}
	heartbeat(2, 409)
	heartbeat(1, 204)
	if err := recoverExpired(ctx, pool); err != nil {
		t.Fatal(err)
	}
	heartbeat(1, 204)
	if _, err := admin.ExecContext(ctx, "UPDATE jobs SET lease_until=now()-interval '1 second' WHERE id=$1", locked); err != nil {
		t.Fatal(err)
	}
	finish("slot1", 1, 409)
	heartbeat(1, 409)
	for attempt := 1; attempt <= 4; attempt++ {
		if attempt > 1 {
			if _, err := admin.ExecContext(ctx, "UPDATE jobs SET lease_until=now()-interval '1 second' WHERE id=$1", locked); err != nil {
				t.Fatal(err)
			}
		}
		done := make(chan error, 2)
		for range 2 {
			go func() { done <- recoverExpired(ctx, pool) }()
		}
		for range 2 {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
		var status string
		var failures int
		if err := pool.QueryRow(ctx, `SELECT j.status,count(*) FROM jobs j JOIN agent_runs r ON r.id=j.run_id
		JOIN job_failures f ON f.job_id=j.id WHERE j.id=$1 AND j.status=r.status AND f.reason='lease_expired'
		GROUP BY j.status`, locked).Scan(&status, &failures); err != nil || failures != attempt {
			t.Fatalf("attempt %d failures %d err %v", attempt, failures, err)
		}
		if attempt == 4 {
			if status != "failed" {
				t.Fatal(status)
			}
			break
		}
		if status != "retry_wait" || runRequest(router, "POST", path, token, "", body).Code != 204 {
			t.Fatal("missing backoff")
		}
		if _, err := admin.ExecContext(ctx, "UPDATE jobs SET available_at=now() WHERE id=$1", locked); err != nil {
			t.Fatal(err)
		}
		if runRequest(router, "POST", path, token, "", body).Code != 200 {
			t.Fatal("missing recovery")
		}
		heartbeat(1, 409)
		finish("slot1", 1, 409)
		heartbeat(1+2*attempt, 204)
	}
	t.Log("4 concurrent Python completions, 1 winner among 16 claims, invalid and expired finishes rejected")
}
