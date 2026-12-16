package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

func runRequest(h http.Handler, method, path, token, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRunValidation(t *testing.T) {
	if !validScopes([]string{"runs:submit", "runs:read"}) || validScopes([]string{"runs:*"}) {
		t.Fatal("invalid scopes")
	}
	for _, key := range []string{"", "a b", strings.Repeat("a", 129)} {
		if keyPattern.MatchString(key) {
			t.Fatal("invalid key accepted")
		}
	}
}

func TestRunsPostgres(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_DB") != "1" {
		t.Skip("set AGENTOS_TEST_DB=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool := localPool()
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	q := db.New(tx)
	router := newRouter(nil, tx)
	owner := func() pgtype.UUID {
		var id pgtype.UUID
		if err := tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES(gen_random_uuid()::text,'disabled') RETURNING id").Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	issue := func(id pgtype.UUID, scopes ...string) string {
		token := secret("aos_k_")
		if _, err := q.IssueKey(ctx, db.IssueKeyParams{UserID: id, Name: "test", KeyHash: digest(token), Scopes: scopes}); err != nil {
			t.Fatal(err)
		}
		return token
	}
	user := owner()
	writer := issue(user, "runs:submit")
	reader := issue(user, "runs:read")
	other := issue(owner(), "runs:read", "runs:submit", "runs:result")
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{UserID: user, Name: "demo", Instructions: "original", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 2, TimeoutSeconds: 30, TokenBudget: 512})
	if err != nil {
		t.Fatal(err)
	}
	path := "/v1/agents/" + agent.ID.String() + "/runs"
	const body = `{"task":"inspect","context":{"a":1,"b":2}}`
	post := func(token, key, input string, want int) string {
		t.Helper()
		rec := runRequest(router, "POST", path, token, key, input)
		if rec.Code != want {
			t.Fatalf("submit got %d want %d", rec.Code, want)
		}
		if want != 202 {
			return ""
		}
		var result struct {
			ID     string `json:"run_id"`
			URL    string `json:"status_url"`
			Status string
		}
		if json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.ID == "" || result.Status != "queued" || result.URL != "/v1/runs/"+result.ID || rec.Header().Get("Location") != result.URL {
			t.Fatal("invalid acceptance")
		}
		return result.URL
	}
	post("", "", body, 401)
	post(reader, "", body, 403)
	post(other, "", body, 404)
	post(writer, "bad key", body, 400)
	post(writer, "", `{"task":" "}`, 400)
	post(writer, "", `{"task":"x","user_id":"fake"}`, 400)
	post(writer, "", `{"task":"x","fallback":"groq"}`, 403)
	post(writer, "", `{"task":"x","fallback":"other"}`, 400)
	post(writer, "", `{"task":"x","fallback":"groq","fallback":"groq"}`, 400)
	url := post(writer, "key", body, 202)
	for token, want := range map[string]int{reader: 403, writer: 403, other: 404, issue(user, "runs:result"): 200} {
		rec := runRequest(router, "GET", url+"/result", token, "", "")
		if rec.Code != want || (want == 200 && !strings.Contains(rec.Body.String(), `"result":null`)) {
			t.Fatalf("queued result got %d want %d", rec.Code, want)
		}
	}
	if post(writer, "key", `{"context":{"b":2,"a":1},"task":"inspect"}`, 202) != url {
		t.Fatal("duplicate run")
	}
	post(writer, "key", `{"task":"changed"}`, 409)
	for token, want := range map[string]int{reader: 200, writer: 403, other: 404, "": 401} {
		events := runRequest(router, "GET", url+"/events", token, "", "")
		if events.Code != want || (want == 200 && strings.Count(events.Body.String(), `"kind":"queued"`) != 1) {
			t.Fatalf("event scope or duplicate: %d", events.Code)
		}
		rec := runRequest(router, "GET", url, token, "", "")
		if rec.Code != want || strings.Contains(rec.Body.String(), "original") || strings.Contains(rec.Body.String(), "inspect") {
			t.Fatalf("status got %d want %d", rec.Code, want)
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE agents SET instructions='edited' WHERE id=$1", agent.ID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM agent_runs r JOIN jobs j ON j.run_id=r.id
WHERE r.agent_id=$1 AND r.agent_snapshot->>'instructions'='original'
AND j.status='queued' AND j.attempts=0`, agent.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("snapshot/job count %d: %v", count, err)
	}
	if post(writer, "", body, 202) == post(writer, "", body, 202) {
		t.Fatal("unkeyed submissions merged")
	}

	for _, cursor := range []string{"-1", "abc", "1&after=2", "2147483648"} {
		if runRequest(router, "GET", url+"/events?after="+cursor, reader, "", "").Code != 400 {
			t.Fatal("invalid cursor accepted")
		}
	}
	// Force event and job inserts to fail independently. Neither may leave a partial run.
	if _, err := tx.Exec(ctx, "CREATE TEMP TABLE run_events (LIKE public.run_events INCLUDING ALL, CHECK(false)) ON COMMIT DROP"); err != nil {
		t.Fatal(err)
	}
	post(writer, "event-rollback", body, 503)
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM agent_runs WHERE idempotency_key='event-rollback' AND agent_id=$1", agent.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("run committed without event", err)
	}
	if _, err := tx.Exec(ctx, "DROP TABLE pg_temp.run_events"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "CREATE TEMP TABLE jobs (run_id uuid CHECK(false)) ON COMMIT DROP"); err != nil {
		t.Fatal(err)
	}
	post(writer, "rollback", body, 503)
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM agent_runs WHERE agent_id=$1", agent.ID).Scan(&count); err != nil || count != 3 {
		t.Fatalf("partial run persisted: %d %v", count, err)
	}
	if _, err := q.ArchiveAgent(ctx, db.ArchiveAgentParams{ID: agent.ID, UserID: user}); err != nil {
		t.Fatal(err)
	}
	post(writer, "new", body, 404)
	if post(writer, "key", body, 202) != url {
		t.Fatal("lost receipt after archive")
	}
}
