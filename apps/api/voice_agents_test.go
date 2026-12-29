package main

import (
	"agentos.local/api/internal/db"
	"context"
	"encoding/json"
	"github.com/go-chi/chi/v5"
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

func TestAgentVoicePhrases(t *testing.T) {
	targets := []voiceTarget{{Agent: "1", Name: "Personal Interview Coach"}, {Agent: "2", Name: "DSA Mentor"}}
	for _, tc := range []struct {
		text, clock string
		day         int
	}{
		{"schedule interview practice every evening", "18:00", -1},
		{"schedule interview practice for SQL every day at 6 p.m. with D S A Mentor", "18:00", -1},
		{"schedule jobs for backend every morning with interview coach", "09:00", -1},
		{"schedule a learning report every Sunday at 8:30 PM with DSA Mentor", "20:30", 0},
	} {
		in, answer := parseVoiceSchedule(tc.text, targets)
		if in.Time != tc.clock || in.Weekday != tc.day || in.Agent == "" {
			t.Fatal(tc.text, in, answer)
		}
	}
	if _, _, ok := voiceMatch("d s a mentor", append(targets, voiceTarget{Agent: "other", Name: "D.S.A. Mentor"})); ok {
		t.Fatal("ambiguous name")
	}
	for _, s := range []string{"read today's technology briefing", "check my latest job opportunities", "read my weekly learning report"} {
		if !voiceReport.MatchString(s) {
			t.Fatal(s)
		}
	}
}

func TestVoiceAgentsDB(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_DB") != "1" {
		t.Skip("requires test database")
	}
	ctx := context.Background()
	pool := localPool()
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	q := db.New(tx)
	token := secret("aos_d_")
	var owner pgtype.UUID
	if err := tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES(gen_random_uuid()::text,'disabled') RETURNING id").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO jarvis_devices VALUES($1,$2,$3,now()+interval '1 hour',now()+interval '1 day')", owner, digest(token), digest(secret("aos_r_"))); err != nil {
		t.Fatal(err)
	}
	create := func(name string) pgtype.UUID {
		agent, err := q.CreateAgent(ctx, db.CreateAgentParams{UserID: owner, Name: name, Instructions: "Answer in one short sentence.", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 4, TimeoutSeconds: 120, TokenBudget: 8192})
		if err != nil {
			t.Fatal(err)
		}
		return agent.ID
	}
	lead, author, reviewer := create("Personal Interview Coach"), create("DSA Mentor"), create("Senior Code Reviewer")
	if _, err := tx.Exec(ctx, "INSERT INTO review_workflows(lead,author,reviewer,name) VALUES($1,$2,$3,'Placement Preparation')", lead, author, reviewer); err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Route("/v1", (&authAPI{store: tx, q: q, desktop: &desktopGate{}}).routes)
	worker := strings.Repeat("a", 64)
	handler := withWorkers(router, tx, worker)
	if runRequest(handler, "GET", "/v1/agents", token, "", "").Code != 403 {
		t.Fatal("device gained dashboard access")
	}
	previewAgent := func(command string, want int, app string, id pgtype.UUID) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"command": command, "plan": true})
		rec := runRequest(handler, "POST", "/v1/desktop/preview", token, "", string(body))
		if rec.Code != want {
			t.Fatalf("%s returned %d", command, rec.Code)
		}
		if want == 200 {
			var out struct {
				Steps  []desktopStep
				Ticket string
			}
			if json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Steps) != 1 || out.Ticket == "" || out.Steps[0].URL != "http://127.0.0.1:5173/#agent="+id.String() || out.Steps[0].App != app {
				t.Fatal(command, rec.Body.String())
			}
		}
	}
	previewAgent("Hey Jarvis, open D S A Mentor.", 200, "Brave", author)
	previewAgent("Open my interview coach agent", 200, "Brave", lead)
	previewAgent("Open agent code reviewer in Chrome", 200, "Chrome", reviewer)
	previewAgent("Open DSA Mentor in AgentOS", 200, "Brave", author)
	previewAgent("Open DSA Mentor and send an email", 400, "", author)
	previewAgent("Open an unknown agent", 400, "", author)
	if _, err := tx.Exec(ctx, "SAVEPOINT catalog_shortcuts"); err != nil {
		t.Fatal(err)
	}
	ids := map[string]pgtype.UUID{"Personal Interview Coach": lead, "DSA Mentor": author, "Senior Code Reviewer": reviewer}
	for name := range catalogProfiles {
		if _, ok := ids[name]; !ok {
			ids[name] = create(name)
		}
	}
	for name, id := range ids {
		previewAgent("Open "+name, 200, "Brave", id)
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO catalog_shortcuts"); err != nil {
		t.Fatal(err)
	}
	type response struct {
		Answer, Ticket, Status, Route string
		Run                           string `json:"run_id"`
	}
	call := func(cmd, previous, poll, ticket string, auto ...bool) response {
		t.Helper()
		var id string
		if err := tx.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(voiceAgentInput{Automatic: len(auto) > 0 && auto[0], RequestID: id, Command: cmd, Previous: previous, Poll: poll, Ticket: ticket})
		rec := runRequest(handler, "POST", "/v1/desktop/agents", token, "", string(body))
		var out response
		if rec.Code >= 300 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatal(rec.Code, rec.Body.String())
		}
		return out
	}
	if !strings.Contains(call("list my agents", "", "", "").Answer, "DSA Mentor") {
		t.Fatal("list")
	}
	first := call("Explain a stack", "", "", "", true)
	if first.Route != "DSA Mentor" {
		t.Fatal(first)
	}
	if call("What is the capital of India?", "", "", "", true).Status != "general" {
		t.Fatal("general fallback")
	}
	if first.Run == "" {
		t.Fatal(first)
	}
	if os.Getenv("TEST_VOICE_QWEN") == "1" {
		var idle bool
		if err := tx.QueryRow(ctx, "SELECT NOT EXISTS(SELECT 1 FROM jobs WHERE status IN ('queued','retry_wait') AND run_id<>$1)", first.Run).Scan(&idle); err != nil || !idle {
			t.Fatal("requires idle queue")
		}
		server := httptest.NewServer(handler)
		defer server.Close()
		c, cancel := context.WithTimeout(ctx, 100*time.Second)
		defer cancel()
		cmd := exec.CommandContext(c, ".venv/Scripts/python.exe", "-m", "gateway.run", "--port", strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port))
		cmd.Dir = "../worker"
		cmd.Env = []string{"AGENTOS_WORKER_TOKEN=" + worker, "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir()}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	} else if _, err := tx.Exec(ctx, `UPDATE agent_runs SET status='completed',result='{"answer":"A stack is LIFO."}' WHERE id=$1`, first.Run); err != nil {
		t.Fatal(err)
	}
	reply := call("", "", first.Run, "")
	if reply.Status != "completed" || reply.Answer == "" {
		t.Fatal(reply)
	}
	follow := call("give me an example", first.Run, "", "", true)
	var same bool
	if err := tx.QueryRow(ctx, "SELECT a.thread_id=b.thread_id FROM chat_turns a JOIN chat_turns b ON b.run_id=$2 WHERE a.run_id=$1", first.Run, follow.Run).Scan(&same); err != nil || !same {
		t.Fatal("follow up", err)
	}
	if call("ask my D S A mentor to explain a stack", "", "", "").Run == "" {
		t.Fatal("explicit agent")
	}
	autoFlow := call("Prepare me for my upcoming backend developer interview", "", "", "", true)
	if autoFlow.Route != "Placement Preparation" || autoFlow.Run == "" {
		t.Fatal("automatic workflow", autoFlow)
	}
	if _, err := tx.Exec(ctx, "UPDATE agents SET archived_at=now() WHERE id=$1", reviewer); err != nil {
		t.Fatal(err)
	}
	previewAgent("Open code reviewer", 400, "", reviewer)
	if got := call("Prepare me for my upcoming backend developer interview", "", "", "", true); got.Route != "Personal Interview Coach" {
		t.Fatal("archived participant", got)
	}
	if _, err := tx.Exec(ctx, "UPDATE agents SET archived_at=NULL WHERE id=$1", reviewer); err != nil {
		t.Fatal(err)
	}
	if follow.Run == "" {
		t.Fatal("follow up")
	}
	if call("run my placement preparation workflow for a Go interview", "", "", "").Run == "" {
		t.Fatal("workflow")
	}
	plan := call("schedule interview practice every evening", "", "", "")
	if plan.Ticket == "" {
		t.Fatal(plan)
	}
	if !strings.Contains(call("confirm schedule", "", "", plan.Ticket).Answer, "saved") {
		t.Fatal("confirmation")
	}
	if !strings.Contains(call("confirm schedule", "", "", plan.Ticket).Answer, "expired") {
		t.Fatal("replay")
	}
	if _, err := tx.Exec(ctx, "INSERT INTO schedule_reports(run_id,schedule_id) SELECT $1,id FROM agent_schedules WHERE agent_id=$2", first.Run, lead); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call("read my interview report", "", "", "").Answer, reply.Answer) {
		t.Fatal("report")
	}
}

func TestAutomaticVoiceSelection(t *testing.T) {
	catalog := []assistantCandidate{
		{voiceTarget: voiceTarget{"1", "DSA Mentor", ""}},
		{voiceTarget: voiceTarget{"2", "Personal Interview Coach", ""}},
		{voiceTarget: voiceTarget{"3", "Senior Code Reviewer", ""}},
		{voiceTarget: voiceTarget{"2", "Placement Preparation", "4"}},
		{voiceTarget: voiceTarget{"5", "Travel Planner", ""}, instructions: "Prepare travel itineraries and hotel suggestions"},
		{voiceTarget: voiceTarget{"6", "SQL Expert", ""}},
	}
	for text, want := range map[string]string{
		"Prepare me for my upcoming backend developer interview": "Placement Preparation",
		"I need a 30-day placement roadmap":                      "Placement Preparation",
		"Can we do a mock interview?":                            "Personal Interview Coach",
		"Ask me five interview questions":                        "Personal Interview Coach",
		"Explain dynamic programming":                            "DSA Mentor",
		"How do linked lists work?":                              "DSA Mentor",
		"Review my code for race conditions":                     "Senior Code Reviewer",
		"Help me debug this runtime error":                       "Senior Code Reviewer",
		"Help me optimize my SQL query":                          "SQL Expert",
		"Suggest a travel itinerary":                             "Travel Planner",
		"Open YouTube and search for interview questions":        "",
		"Schedule interview practice every day":                  "",
		"Tell me the capital of India":                           "",
	} {
		got, tie := chooseAssistant(normalizedRequest(text), catalog)

		if tie || got.Name != want {
			t.Errorf("%q: got %q tie=%v", text, got.Name, tie)
		}
	}
	cross := assistantCandidate{voiceTarget: voiceTarget{"2", "Technical readiness", "5"}, roles: [3]string{"Personal Interview Coach", "DSA Mentor", "Senior Code Reviewer"}}
	if got, tie := chooseAssistant("explain binary search and review my code", append(catalog, cross)); tie || got.Flow != "5" {
		t.Fatal("combined roles", got)
	}
	for _, line := range []string{"What's its time complexity?", "Ask me another one", "My answer is 42", "Give me an example"} {
		text := normalizedRequest(line)
		if !referBack.MatchString(text) && !followIntent.MatchString(text) {
			t.Errorf("missed follow-up %s", line)
		}
	}
	duplicate := append(catalog, assistantCandidate{voiceTarget: voiceTarget{"7", "DSA-Mentor", ""}})
	if _, tie := chooseAssistant("explain binary search", duplicate); !tie {
		t.Fatal("ambiguous route")
	}
}
