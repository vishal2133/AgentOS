package main

import (
	"agentos.local/api/internal/db"
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgtype"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNextOccurrence(t *testing.T) {
	now := time.Date(2026, 12, 26, 3, 30, 0, 0, time.UTC)
	for _, tc := range []struct {
		clock string
		day   int
		want  string
	}{{"09:00", -1, "2026-12-27 09:00"}, {"09:01", -1, "2026-12-26 09:01"}, {"08:00", 6, "2027-01-02 08:00"}} {
		due, err := nextOccurrence(now, "Asia/Kolkata", tc.clock, tc.day)
		if err != nil || due.Format("2006-01-02 15:04") != tc.want {
			t.Fatal(due, err)
		}
	}
	if _, err := nextOccurrence(now, "Asia/Kolkata", "25:00", 0); err == nil {
		t.Fatal("invalid time")
	}
	if _, err := nextOccurrence(now, "bogus", "08:00", 0); err == nil {
		t.Fatal("invalid timezone")
	}
}

func TestScheduleDB(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_DB") != "1" {
		t.Skip("requires database")
	}
	ctx := context.Background()
	pool := localPool()
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var safe bool
	if err := tx.QueryRow(ctx, "SELECT NOT EXISTS(SELECT 1 FROM agent_schedules WHERE NOT removed) AND NOT EXISTS(SELECT 1 FROM jobs WHERE status IN ('queued','retry_wait'))").Scan(&safe); err != nil || !safe {
		t.Fatal("requires idle test database", err)
	}
	var owner pgtype.UUID
	if err := tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES(gen_random_uuid()::text,'disabled') RETURNING id").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	q := db.New(tx)
	token := secret("aos_s_")
	if _, err := q.StartSession(ctx, db.StartSessionParams{UserID: owner, TokenHash: digest(token)}); err != nil {
		t.Fatal(err)
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{UserID: owner, Name: "Coach", Instructions: "Respond briefly", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 4, TimeoutSeconds: 120, TokenBudget: 8192})
	if err != nil {
		t.Fatal(err)
	}
	worker := strings.Repeat("b", 64)
	router := withWorkers(newRouter(nil, tx), tx, worker)
	call := func(data string, want int) string {
		t.Helper()
		method := "POST"
		if data == "" {
			method = "GET"
		}
		rec := runRequest(router, method, "/v1/schedules", token, "", data)
		if rec.Code != want {
			t.Fatal(data, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	tick := func() {
		t.Helper()
		if err := dispatchSchedule(ctx, tx, func(ctx context.Context, k, v string) ([]webSource, error) {
			return []webSource{{Title: "sample", Publisher: "Example", Kind: "Title only", Link: "https://example.org/job"}}, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"interview", "learning", "news", "jobs"} {
		var result struct{ ID string }
		body := `{"action":"create","kind":"` + kind + `","agent":"` + agent.ID.String() + `","zone":"Asia/Kolkata","weekday":1,"time":"09:00","topic":"backend"}`
		call(strings.Replace(body, "09:00", "99:00", 1), 400)
		if json.Unmarshal([]byte(call(body, 200)), &result) != nil || result.ID == "" {
			t.Fatal("create")
		}
		action := func(a string) string { return `{"action":"` + a + `","id":"` + result.ID + `"}` }
		call(action("pause"), 200)
		call(action("run"), 409)
		call(action("resume"), 200)
		if kind == "learning" {
			if _, err := tx.Exec(ctx, "UPDATE agent_schedules SET dispatch_attempts=3,lease_until=now()-interval '1 minute' WHERE id=$1", result.ID); err != nil {
				t.Fatal(err)
			}
			tick()
			if !strings.Contains(call("", 200), "three interrupted") {
				t.Fatal("retry cap")
			}
			call(action("resume"), 200)
		}
		if kind == "interview" {
			if _, err := tx.Exec(ctx, "UPDATE agent_schedules SET next_at=now()-interval '28 days' WHERE id=$1", result.ID); err != nil {
				t.Fatal(err)
			}
		} else {
			call(action("run"), 200)
		}
		tick()
		tick()
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM schedule_reports WHERE schedule_id=$1", result.ID).Scan(&count); err != nil || count != 1 {
			t.Fatal("wrong report count", count, err)
		}
		if !strings.Contains(call("", 200), "queued") {
			t.Fatal("missing report")
		}
		if kind == "interview" && os.Getenv("TEST_SCHEDULE_QWEN") == "1" {
			server := httptest.NewServer(router)
			defer server.Close()
			c, cancel := context.WithTimeout(ctx, 120*time.Second)
			defer cancel()
			cmd := exec.CommandContext(c, ".venv/Scripts/python.exe", "-m", "gateway.run", "--port", strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port))
			cmd.Dir = "../worker"
			cmd.Env = []string{"AGENTOS_WORKER_TOKEN=" + worker, "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir()}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(string(out), err)
			}
			if !strings.Contains(call("", 200), "completed") {
				t.Fatal(call("", 200))
			}
			t.Log("scheduled Qwen report completed")
		}
		if kind == "news" {
			if _, err := tx.Exec(ctx, "UPDATE agent_runs SET status='completed' WHERE id IN (SELECT run_id FROM schedule_reports WHERE schedule_id=$1)", result.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, "UPDATE agent_schedules SET next_at=now()-interval '1 day' WHERE id=$1", result.ID); err != nil {
				t.Fatal(err)
			}
			tick()
			if !strings.Contains(call("", 200), "No new matching links") {
				t.Fatal("duplicate source reported")
			}
		}
		call(action("delete"), 200)
		if strings.Contains(call("", 200), result.ID) {
			t.Fatal("removed schedule")
		}
	}
}

func TestScheduleFeeds(t *testing.T) {
	if os.Getenv("TEST_SCHEDULE_FEEDS") != "1" {
		t.Skip("opt-in public feeds")
	}
	for kind, topic := range map[string]string{"news": "technology", "jobs": "backend"} {
		results, err := scheduledLookup(context.Background(), kind, topic)
		if err != nil || len(results) == 0 {
			t.Error(kind, err)
		} else {
			t.Log(kind, len(results))
		}
	}
}
