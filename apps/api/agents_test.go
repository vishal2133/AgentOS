package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestAgentValidation(t *testing.T) {
	for _, body := range []string{
		`{}`, `{"name":" "}`, `{"name":null}`, `{"name":"x","name":"y"}`, `{"instructions":" "}`,
		`{"limits":{}}`, `{"limits":{"max_iterations":11}}`, `{"limits":{"max_retries":4}}`,
		`{"limits":{"max_tool_calls":-1}}`, `{"limits":{"timeout_seconds":181}}`,
		`{"limits":{"token_budget":0}}`, `{"limits":{"max_retries":null}}`,
		`{"model_config":{"model":"qwen3:8b"}}`, `{"model_config":{"provider":"cloud"}}`,
		`{"model_config":{"url":"test"}}`, `{"user_id":"other"}`, `{"tools":["shell"]}`,
		`{"name":"ok"}{}`, `{"instructions":"` + strings.Repeat("x", 4096) + `"}`,
	} {
		rec := httptest.NewRecorder()
		if _, ok := readAgent(rec, httptest.NewRequest("PATCH", "/", strings.NewReader(body)), false); ok || rec.Code != 400 {
			t.Errorf("invalid body accepted: %.70s", body)
		}
	}
	if validScopes([]string{"agents:write"}) || !validScopes([]string{"agents:read", "agents:write"}) {
		t.Fatal("scope validation")
	}
}

func TestAgentsPostgres(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_DB") != "1" {
		t.Skip("set AGENTOS_TEST_DB=1 for PostgreSQL")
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
	owner := func() string {
		t.Helper()
		var id pgtype.UUID
		if err := tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES(gen_random_uuid()::text || '@example.invalid','disabled') RETURNING id").Scan(&id); err != nil {
			t.Fatal(err)
		}
		token := secret("aos_s_")
		if _, err := q.StartSession(ctx, db.StartSessionParams{TokenHash: digest(token), UserID: id}); err != nil {
			t.Fatal(err)
		}
		return token
	}
	first, other := owner(), owner()
	router := newRouter(nil, tx)
	call := func(method, path, token, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/v1/"+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d want %d", method, path, rec.Code, want)
		}
		return rec.Body.String()
	}
	key := func(scopes string) string {
		var issued struct{ Key string }
		raw := call("POST", "api-keys", first, `{"name":"test","scopes":`+scopes+`}`, 201)
		if json.Unmarshal([]byte(raw), &issued) != nil || issued.Key == "" {
			t.Fatal("key issuance")
		}
		return issued.Key
	}
	reader, writer := key(`["agents:read"]`), key(`["agents:read","agents:write"]`)
	body := `{"name":"Demo","instructions":"Inspect logs"}`
	call("GET", "agents", "", "", 401)
	call("POST", "agents", reader, body, 403)
	call("POST", "agents", writer, `{"name":"missing instructions"}`, 400)
	created := call("POST", "agents", writer, body, 201)
	var row struct{ ID string }
	if json.Unmarshal([]byte(created), &row) != nil || row.ID == "" || !strings.Contains(created, `"max_iterations":10`) || !strings.Contains(created, "qwen3:4b") {
		t.Fatal("bad defaults")
	}
	path := "agents/" + row.ID
	call("POST", "agents", first, strings.Replace(body, "Demo", "demo", 1), 409)
	call("GET", "agents/bad", reader, "", 400)
	call("GET", "agents?limit=101", reader, "", 400)
	call("GET", "agents?limit=1", reader, "", 200)
	call("GET", path, reader, "", 200)
	call("PATCH", path, reader, body, 403)
	call("DELETE", path, reader, "", 403)
	call("POST", "agents", other, body, 201)
	if strings.Contains(call("GET", "agents", other, "", 200), row.ID) {
		t.Fatal("owner leak")
	}
	call("GET", path, other, "", 404)
	call("PATCH", path, other, body, 404)
	call("DELETE", path, other, "", 404)
	call("PATCH", path, writer, `{"limits":{"max_retries":0,"max_tool_calls":0}}`, 200)
	saved := call("GET", path, reader, "", 200)
	t.Run("WorkerContract", func(t *testing.T) {
		checkWorkerContract(t, saved)
	})
	for _, fragment := range []string{`"max_retries":0`, `"max_tool_calls":0`, `"timeout_seconds":180`, "Inspect logs"} {
		if !strings.Contains(saved, fragment) {
			t.Fatal("partial update lost a value")
		}
	}
	call("DELETE", path, writer, "", 204)
	call("GET", path, reader, "", 404)
	call("PATCH", path, writer, body, 404)
	if strings.Contains(call("GET", "agents", reader, "", 200), row.ID) {
		t.Fatal("archive visible")
	}
	call("POST", "agents", writer, body, 201)
}
