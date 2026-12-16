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
	"github.com/go-chi/chi/v5"
)

func TestScopesAndLoginBudget(t *testing.T) {
	for _, bad := range [][]string{nil, {"*"}, {"keys:write"}, {"keys:read", "keys:read"}} {
		if validScopes(bad) {
			t.Fatal("accepted invalid scopes")
		}
	}
	if !validScopes([]string{"keys:read", "identity:read"}) {
		t.Fatal("valid scopes rejected")
	}
	var a authAPI
	for i := 0; i < 10; i++ {
		if !a.allowLogin() {
			t.Fatal("early limit")
		}
	}
	if a.allowLogin() {
		t.Fatal("login budget exceeded")
	}
}

func TestAuthPostgres(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_DB") != "1" {
		t.Skip("set AGENTOS_TEST_DB=1 for PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	pool := localPool()
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	// Shadow existing operator data when rerunning after local setup.
	var populated bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users)").Scan(&populated); err != nil {
		t.Fatal(err)
	}
	if populated {
		for _, table := range []string{"users", "operator_sessions", "api_keys", "audit_events"} {
			if _, err := tx.Exec(ctx, "CREATE TEMP TABLE "+table+" (LIKE public."+table+" INCLUDING ALL) ON COMMIT DROP"); err != nil {
				t.Fatal(err)
			}
		}
	}
	q := db.New(tx)
	password, err := bootstrap(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bootstrap(ctx, q); err == nil {
		t.Fatal("duplicate operator")
	}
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
		if want == 201 && rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable secret")
		}
		return rec.Body.String()
	}
	login := func() string {
		var out struct{ Token string }
		s := call("POST", "auth/login", "", "{\"password\":\""+password+"\"}", 200)
		if json.Unmarshal([]byte(s), &out) != nil || out.Token == "" {
			t.Fatal("missing session")
		}
		return out.Token
	}
	call("GET", "api-keys", "", "", 401)
	call("GET", "auth/me", secret("aos_k_"), "", 401)
	call("POST", "auth/login", "", "{\"password\":\"bad\"}", 401)
	session := login()
	call("POST", "api-keys", session, `{"name":"bad","scopes":["*"]}`, 400)
	call("POST", "api-keys", session, `{"name":"bad","scopes":["keys:read"],"owner":"a"}`, 400)
	var result struct {
		Key      string
		Metadata struct{ ID string }
	}
	s := call("POST", "api-keys", session, `{"name":"demo","scopes":["identity:read"]}`, 201)
	if json.Unmarshal([]byte(s), &result) != nil || result.Key == "" || result.Metadata.ID == "" {
		t.Fatal("missing issued key")
	}
	key := result.Key
	// Use the real session, policy and audit database with a fake launcher.
	original := router
	calls := 0
	gate := &desktopGate{launch: func(action desktopAction) error {
		calls++
		if action.URL != "https://www.youtube.com/results?search_query=privateSearch" {
			t.Fatal("wrong destination")
		}
		return os.ErrNotExist
	}}
	mock := chi.NewRouter()
	mock.Route("/v1", (&authAPI{store: tx, q: q, desktop: gate}).routes)
	router = mock
	gate.propose = func(ctx context.Context, text string) ([]string, error) {
		if text == "invalid" {
			return []string{"open calculator", "delete file secret"}, nil
		}
		return []string{"Open Notepad"}, nil
	}
	call("POST", "desktop/plan", key, `{"command":"anything"}`, 403)
	call("POST", "desktop/plan", session, `{"command":"invalid"}`, 422)
	proposal := call("POST", "desktop/plan", session, `{"command":"I need a text editor"}`, 200)
	if calls != 0 || !strings.Contains(proposal, "Notepad") || !strings.Contains(proposal, "ticket") {
		t.Fatal("unexpected planning side effect or proposal")
	}
	call("POST", "desktop/preview", key, "{}", 403)
	call("POST", "desktop/confirm", "", "{}", 401)
	call("POST", "desktop/preview", session, `{"command":"Open Calculator","arguments":"extra"}`, 400)
	var preview struct{ Ticket string }
	if json.Unmarshal([]byte(call("POST", "desktop/preview", session, `{"command":"Search YouTube for privateSearch"}`, 200)), &preview) != nil || preview.Ticket == "" || calls != 0 {
		t.Fatal("preview failed")
	}
	body := `{"ticket":"` + preview.Ticket + `"}`
	call("POST", "desktop/confirm", session, `{"ticket":"`+preview.Ticket+`","app":"Notepad"}`, 400)
	call("POST", "desktop/confirm", session, body, 502)
	call("POST", "desktop/confirm", session, body, 409)
	log := call("GET", "audit", session, "", 200)
	if calls != 1 || strings.Contains(log, "privateSearch") || strings.Contains(log, preview.Ticket) || !strings.Contains(log, "desktop.failed") || !strings.Contains(log, "desktop.approved") {
		t.Fatal("desktop audit or replay")
	}
	gate.home = t.TempDir()
	gate.last = time.Time{}
	call("POST", "desktop/preview", session, `{"command":"List files"}`, 400)
	call("POST", "desktop/preview", session, `{"command":"Create note Private then delete file Private","plan":true}`, 400)
	response := call("POST", "desktop/preview", session, `{"command":"Create note Private saying confidentialText then read note Private","plan":true}`, 200)
	if json.Unmarshal([]byte(response), &preview) != nil || !strings.Contains(response, "Private.txt") {
		t.Fatal("bad plan")
	}
	if entries, err := os.ReadDir(gate.home); err != nil || len(entries) != 0 {
		t.Fatal("side effect before confirmation")
	}
	confirmed := call("POST", "desktop/confirm", session, `{"ticket":"`+preview.Ticket+`"}`, 200)
	if !strings.Contains(confirmed, "confidentialText") {
		t.Fatal("missing note result")
	}
	log = call("GET", "audit", session, "", 200)
	if strings.Contains(log, "confidentialText") || strings.Contains(log, "Private.txt") || !strings.Contains(log, "desktop.completed") {
		t.Fatal("file audit")
	}
	router = original
	path := "api-keys/" + result.Metadata.ID
	call("GET", "auth/me", key, "", 200)
	call("GET", "api-keys", key, "", 403)
	call("POST", "api-keys", key, "", 403)
	call("DELETE", path, key, "", 403)
	list := call("GET", "api-keys", session, "", 200)
	if strings.Contains(list, key) || strings.Contains(list, "hash") || !strings.Contains(list, result.Metadata.ID) {
		t.Fatal("unexpected metadata")
	}
	call("DELETE", path, session, "", 204)
	call("DELETE", path, session, "", 204)
	call("GET", "auth/me", key, "", 401)
	history := call("GET", "audit", session, "", 200)
	for _, event := range []string{"login.failed", "login.succeeded", "key.issued", "key.revoked"} {
		if !strings.Contains(history, event) {
			t.Fatal("missing security event", event)
		}
	}
	for _, sensitive := range []string{password, key, session, "hash", "password"} {
		if strings.Contains(history, sensitive) {
			t.Fatal("sensitive audit field")
		}
	}
	call("POST", "auth/logout", session, "", 204)
	call("GET", "api-keys", session, "", 401)
	expired := secret("aos_s_")
	if _, err := tx.Exec(ctx, "INSERT INTO operator_sessions SELECT $1,id,now()-interval '1 minute' FROM users WHERE email=$2", digest(expired), operator); err != nil {
		t.Fatal(err)
	}
	call("GET", "api-keys", expired, "", 401)
}
