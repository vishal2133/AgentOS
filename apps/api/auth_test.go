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

	"agentos.local/api/internal/connected"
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
		for _, table := range []string{"users", "operator_sessions", "api_keys", "audit_events", "jarvis_memory", "jarvis_tasks", "jarvis_alerts", "jarvis_calendar_state", "jarvis_devices"} {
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
	t.Run("remembered browser", func(t *testing.T) {
		request := func(method, path, site, cookie, auth string, want int) *httptest.ResponseRecorder {
			data, _ := json.Marshal(map[string]any{"password": password, "remember": true})
			req := httptest.NewRequest(method, "http://127.0.0.1:5173/v1/auth/"+path, strings.NewReader(string(data)))
			req.Header.Set("Sec-Fetch-Site", site)
			req.Header.Set("Origin", "http://127.0.0.1:5173")
			if cookie != "" {
				req.Header.Set("Cookie", dashboardCookie+"="+cookie)
			}
			if auth != "" {
				req.Header.Set("Authorization", "Bearer "+auth)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != want {
				t.Fatalf("%s status %d, want %d", path, rec.Code, want)
			}
			return rec
		}
		request("POST", "login", "cross-site", "", "", 403)
		login := request("POST", "login", "same-origin", "", "", 200)
		cookies := login.Result().Cookies()
		if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].MaxAge != 2592000 || strings.Contains(login.Body.String(), cookies[0].Value) {
			t.Fatal("cookie settings")
		}
		value := cookies[0].Value
		request("GET", "me", "same-origin", value, "dashboard", 200)
		request("GET", "me", "same-origin", value, "", 401)
		request("GET", "me", "cross-site", value, "dashboard", 401)
		request("GET", "me", "same-origin", "", value, 401)
		logout := request("POST", "logout", "same-origin", value, "dashboard", 204)
		if logout.Result().Cookies()[0].MaxAge >= 0 {
			t.Fatal("cookie remains")
		}
		request("GET", "me", "same-origin", value, "dashboard", 401)
	})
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
	var device, rotated struct{ Token, Refresh string }
	call("POST", "desktop/enroll", "", `{"password":"wrong"}`, 401)
	if json.Unmarshal([]byte(call("POST", "desktop/enroll", "", "{\"password\":\""+password+"\"}", 200)), &device) != nil || device.Refresh == "" {
		t.Fatal("device enrollment")
	}
	call("GET", "api-keys", device.Token, "", 403)
	call("POST", "desktop/reminders", device.Token, `{}`, 200)
	call("POST", "desktop/renew", key, `{}`, 401)
	call("POST", "desktop/renew", device.Token, `{}`, 401)
	if _, err := tx.Exec(ctx, "UPDATE jarvis_devices SET access_until=now()"); err != nil {
		t.Fatal(err)
	}
	call("POST", "desktop/reminders", device.Token, `{}`, 401)
	if json.Unmarshal([]byte(call("POST", "desktop/renew", device.Refresh, `{}`, 200)), &rotated) != nil || rotated.Refresh == device.Refresh {
		t.Fatal("rotation")
	}
	call("POST", "desktop/renew", device.Refresh, `{}`, 401)
	call("POST", "desktop/reminders", rotated.Token, `{}`, 200)
	call("POST", "desktop/forget", rotated.Refresh, `{}`, 204)
	call("POST", "desktop/renew", rotated.Refresh, `{}`, 401)
	call("POST", "desktop/reminders", rotated.Token, `{}`, 401)
	if json.Unmarshal([]byte(call("POST", "desktop/enroll", "", "{\"password\":\""+password+"\"}", 200)), &device) != nil {
		t.Fatal("re-enrollment")
	}
	if _, err := tx.Exec(ctx, "UPDATE jarvis_devices SET refresh_until=now(),access_until=now()"); err != nil {
		t.Fatal(err)
	}
	call("POST", "desktop/renew", device.Refresh, `{}`, 401)
	call("POST", "desktop/reminders", device.Token, `{}`, 401)
	gate.propose = func(ctx context.Context, text string) ([]string, error) {
		if text == "invalid" {
			return []string{"open calculator", "delete file secret"}, nil
		}
		return []string{"Open Notepad"}, nil
	}
	call("POST", "desktop/plan", key, `{"command":"anything"}`, 403)
	call("POST", "desktop/chat", key, `{"question":"hello"}`, 403)
	call("GET", "desktop/memory", key, "", 403)
	call("DELETE", "desktop/memory", key, "", 403)
	call("POST", "desktop/chat", session, `{"question":"test","memory":true,"auto":true}`, 400)
	call("POST", "desktop/chat", session, `{"question":"test","memory":true,"history":[{"question":"a","answer":"b"}]}`, 400)
	if !strings.Contains(call("GET", "desktop/memory", session, "", 200), `"history":[]`) {
		t.Fatal("unexpected memory")
	}
	call("POST", "desktop/chat", session, `{"question":"hello","ticket":"anything"}`, 400)
	call("POST", "desktop/chat", session, `{"question":"hello","history":[{},{},{},{}]}`, 400)
	call("POST", "desktop/chat", session, `{"question":"hello","history":[{"question":"bad"}]}`, 400)
	if os.Getenv("AGENTOS_TEST_CHAT") == "1" {
		first := conversationInput{Memory: true, Question: "My fictional project is called Cedar Finch. Repeat the name."}
		var turn speechTurn
		chatSession := session
		for _, question := range []string{first.Question, "What was the name I gave my project?"} {
			first.Question = question
			data, _ := json.Marshal(first)
			response := call("POST", "desktop/chat", chatSession, string(data), 200)
			if json.Unmarshal([]byte(response), &turn) != nil || !strings.Contains(strings.ToLower(turn.Answer), "cedar finch") || calls != 0 {
				t.Fatal("local chat recall failed", response)
			}
			if chatSession == session {
				// Simulate five unrelated turns before a new sign-in, without more model calls.
				if _, err := tx.Exec(ctx, `UPDATE jarvis_memory SET turns=turns ||
				 (SELECT jsonb_agg(jsonb_build_object('question','Say hello','answer','Hello')) FROM generate_series(1,5))`); err != nil {
					t.Fatal(err)
				}
				chatSession = login()
			}
			if !strings.Contains(call("GET", "desktop/memory", chatSession, "", 200), "Cedar Finch") {
				t.Fatal("memory missing")
			}
		}
		call("DELETE", "desktop/memory", session, "", 200)
		if !strings.Contains(call("GET", "desktop/memory", session, "", 200), `"history":[]`) {
			t.Fatal("memory not cleared")
		}
	}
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
	t.Setenv("LOCALAPPDATA", t.TempDir())
	for _, test := range []struct{ command, want string }{{"Add task revise arrays", "Added task 1"}, {"list tasks", "revise arrays"}, {"complete task 1", "completed."}, {"list tasks", "No pending tasks"}, {"reopen task 1", "reopened."}, {"Remind me to study tomorrow at 5 PM", "Reminder set"}, {"list tomorrow's tasks", "study"}, {"sync task 2", "Local only"}, {"Remind me to stretch every day at 8 AM", "Repeats daily"}} {
		gate.last = time.Time{}
		data := call("POST", "desktop/preview", session, `{"command":"`+test.command+`","plan":true}`, 200)
		if json.Unmarshal([]byte(data), &preview) != nil {
			t.Fatal("task preview")
		}
		res := call("POST", "desktop/confirm", session, `{"ticket":"`+preview.Ticket+`"}`, 200)
		if !strings.Contains(res, test.want) {
			t.Fatal(test.command, res)
		}
	}
	poll := func() string { return call("POST", "desktop/reminders", session, `{"ack":0}`, 200) }
	call("POST", "desktop/reminders", key, `{"ack":0}`, 403)
	if strings.Contains(poll(), "study") {
		t.Fatal("early reminder")
	}
	if _, err := tx.Exec(ctx, "UPDATE jarvis_tasks SET due_at=now()-interval '1 minute' WHERE number=2"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(poll(), "study") || !strings.Contains(poll(), "study") {
		t.Fatal("missed unacknowledged reminder")
	}
	call("POST", "desktop/reminders", session, `{"ack":2}`, 200)
	if strings.Contains(poll(), "study") {
		t.Fatal("repeated reminder")
	}
	if _, err := tx.Exec(ctx, "UPDATE jarvis_tasks SET due_at=now()-interval '3 days' WHERE number=3"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(poll(), "stretch") {
		t.Fatal("missing recurrence")
	}
	call("POST", "desktop/reminders", session, `{"ack":3}`, 200)
	if strings.Contains(poll(), "stretch") {
		t.Fatal("duplicate recurrence")
	}
	gate.last = time.Time{}
	data := call("POST", "desktop/preview", session, `{"command":"snooze task 3 for 10 minutes","plan":true}`, 200)
	if json.Unmarshal([]byte(data), &preview) != nil {
		t.Fatal("preview snooze")
	}
	if !strings.Contains(call("POST", "desktop/confirm", session, `{"ticket":"`+preview.Ticket+`"}`, 200), "Snoozed task 3") {
		t.Fatal("snooze")
	}
	var originalDue, afterDue time.Time
	if err := tx.QueryRow(ctx, "UPDATE jarvis_tasks SET snoozed_until=now()-interval '1 second' WHERE number=3 AND snoozed_until>now() RETURNING due_at").Scan(&originalDue); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(poll(), "stretch") {
		t.Fatal("snooze missing")
	}
	call("POST", "desktop/reminders", session, `{"ack":3}`, 200)
	if err := tx.QueryRow(ctx, "SELECT due_at FROM jarvis_tasks WHERE number=3 AND snoozed_until IS NULL").Scan(&afterDue); err != nil || !originalDue.Equal(afterDue) {
		t.Fatal("snooze moved series", err)
	}
	call("POST", "desktop/proactive", key, "{}", 403)
	var owner principal
	if err := tx.QueryRow(ctx, "SELECT id FROM users WHERE email=$1", operator).Scan(&owner.owner); err != nil {
		t.Fatal(err)
	}
	check := authAPI{store: tx}
	window := connected.CalendarWindow{Until: time.Now().Add(7 * 24 * time.Hour)}
	if _, err := check.saveCalendar(ctx, owner, window, time.Now()); err != nil {
		t.Fatal(err)
	}
	window.Entries = []connected.CalendarEntry{{ID: "sample", Title: "demo", Start: time.Now().Add(time.Hour), End: time.Now().Add(2 * time.Hour)}}
	if changes, err := check.saveCalendar(ctx, owner, window, time.Now()); err != nil || len(changes) != 1 {
		t.Fatal("state round trip", err)
	}
	var linked linkedTask
	if err := tx.QueryRow(ctx, "UPDATE jarvis_tasks SET synced=true WHERE number=2 RETURNING number,replace(event_id::text,'-',''),title,due_at,notified_at").Scan(&linked.Number, &linked.ID, &linked.Title, &linked.Due, &linked.Last); err != nil {
		t.Fatal(err)
	}
	moved := connected.LinkedReminder{Title: "Moved reminder", Due: time.Now().Add(time.Hour).Truncate(time.Second)}
	if msg, err := check.applyLinked(ctx, owner, linked, moved); err != nil || msg == "" {
		t.Fatal("move", err)
	}
	if msg, err := check.applyLinked(ctx, owner, linked, connected.LinkedReminder{Cancelled: true}); err != nil || msg != "" {
		t.Fatal("stale cancellation", err)
	}
	linked.Title, linked.Due, linked.Last = moved.Title, moved.Due, nil
	if msg, err := check.applyLinked(ctx, owner, linked, connected.LinkedReminder{Cancelled: true}); err != nil || msg == "" {
		t.Fatal("cancel", err)
	}
	evening := time.Date(2030, 1, 1, 18, 0, 0, 0, indiaTime)
	for i, when := range []time.Time{evening.Add(-time.Minute), evening, evening.Add(time.Minute)} {
		msg, err := check.evening(ctx, owner, when)
		if err != nil || (msg != "") != (i == 1) {
			t.Fatalf("evening check %d failed: %v", i, err)
		}
	}
	call("POST", "desktop/proactive", session, "{}", 200)
	if strings.Contains(call("POST", "desktop/proactive", session, "{}", 200), "unfinished") {
		t.Fatal("duplicate")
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
