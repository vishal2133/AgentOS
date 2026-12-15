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
		for _, table := range []string{"users", "operator_sessions", "api_keys"} {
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
	call("POST", "auth/logout", session, "", 204)
	call("GET", "api-keys", session, "", 401)
	expired := secret("aos_s_")
	if _, err := tx.Exec(ctx, "INSERT INTO operator_sessions SELECT $1,id,now()-interval '1 minute' FROM users WHERE email=$2", digest(expired), operator); err != nil {
		t.Fatal(err)
	}
	call("GET", "api-keys", expired, "", 401)
}
