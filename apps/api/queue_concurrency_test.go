package main

import (
	"context"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// tests/queue.ps1 supplies an isolated cluster because this test commits data.
func TestConcurrentQueue(t *testing.T) {
	port := os.Getenv("AGENTOS_QUEUE_TEST_PORT")
	if port == "" {
		t.Skip("run tests/queue.ps1 for an isolated database")
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		t.Fatal("invalid test port")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Second)
	defer cancel()
	addr := "@127.0.0.1:" + port + "/queue_test?sslmode=disable"
	admin, err := pgx.ParseConfig("postgres://postgres" + addr)
	if err != nil {
		t.Fatal(err)
	}
	admin.Password = os.Getenv("POSTGRES_PASSWORD")
	sqlDB := stdlib.OpenDB(*admin)
	defer sqlDB.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, sqlDB, "../../database/migrations"); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig("postgres://agentos_api" + addr)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Password = os.Getenv("AGENTOS_PASSWORD")
	cfg.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var owner pgtype.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES('queue@example.invalid','disabled') RETURNING id").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	q := db.New(pool)
	token := secret("aos_k_")
	if _, err := q.IssueKey(ctx, db.IssueKeyParams{UserID: owner, KeyHash: digest(token), Name: "queue", Scopes: []string{"runs:submit", "runs:read", "runs:result"}}); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("AGENTOS_TEST_LOAD") == "1" {
		testLoad(t, ctx, pool, cfg, owner, token)
		return
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{UserID: owner, Name: "test", Instructions: "test", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 1, TimeoutSeconds: 10, TokenBudget: 50})
	if err != nil {
		t.Fatal(err)
	}
	router := newRouter(nil, pool)
	const n = 16
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, n)
	for range n {
		go func() {
			<-start
			results <- runRequest(router, "POST", "/v1/agents/"+agent.ID.String()+"/runs", token, "same-key", `{"task":"probe"}`)
		}()
	}
	close(start)
	var url string
	for range n {
		rec := <-results
		location := rec.Header().Get("Location")
		if rec.Code != 202 || location == "" || (url != "" && location != url) {
			t.Fatalf("inconsistent acceptance: %d %s", rec.Code, location)
		}
		url = location
	}
	// Reopen the client pool and rebuild the router to exclude in-memory state.
	pool.Close()
	fresh, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if rec := runRequest(newRouter(nil, fresh), "GET", url, token, "", ""); rec.Code != 200 {
		t.Fatalf("status after reconnect: %d", rec.Code)
	}
	if got := runRequest(newRouter(nil, fresh), "GET", url+"/events", token, "", ""); got.Code != 200 || !strings.Contains(got.Body.String(), `"next_after":1`) {
		t.Fatal("expected one committed submission event after reconnect")
	}
	var runs, jobs int
	if err := fresh.QueryRow(ctx, "SELECT (SELECT count(*) FROM agent_runs), (SELECT count(*) FROM jobs)").Scan(&runs, &jobs); err != nil || runs != 1 || jobs != 1 {
		t.Fatalf("runs=%d jobs=%d err=%v", runs, jobs, err)
	}
	t.Logf("%d concurrent submissions, %d run, %d job", n, runs, jobs)
	t.Run("Dashboard", func(t *testing.T) { testDashboard(t, ctx, fresh, token, owner) })
	t.Run("WorkerClaims", func(t *testing.T) {
		testClaims(t, ctx, fresh, sqlDB, token, agent.ID.String())
	})
	if !t.Failed() {
		t.Run("Engine", func(t *testing.T) {
			testEngine(t, ctx, fresh, token, owner)
		})
		t.Run("Tools", func(t *testing.T) {
			testTools(t, ctx, fresh, token, owner, sqlDB)
		})
		if os.Getenv("AGENTOS_TEST_INCIDENT") == "1" {
			if os.Getenv("AGENTOS_TEST_WEB") == "1" {
				t.Run("Browser", func(t *testing.T) { testBrowser(t, ctx, fresh) })
			}
			t.Run("Incident", func(t *testing.T) { testIncident(t, ctx, fresh, token, owner) })
		}
	}
}
