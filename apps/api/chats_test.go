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

func TestAgentChatDB(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_DB") != "1" {
		t.Skip("requires PostgreSQL")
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
	token := secret("aos_s_")
	var owner pgtype.UUID
	if err := tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES(gen_random_uuid()::text,'disabled') RETURNING id").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if _, err := q.StartSession(ctx, db.StartSessionParams{UserID: owner, TokenHash: digest(token)}); err != nil {
		t.Fatal(err)
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{UserID: owner, Name: "test", Instructions: "Answer briefly", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 4, TimeoutSeconds: 120, TokenBudget: 8192})
	if err != nil {
		t.Fatal(err)
	}
	worker := strings.Repeat("a", 64)
	router := withWorkers(newRouter(nil, tx), tx, worker)
	path := "/v1/agents/" + agent.ID.String() + "/chats"
	const thread = "88c7d485-aaa1-4c4b-b22b-46f8369dbd65"
	body := `{"thread":"` + thread + `","task":"Test my chat. What is the project code on page 2?","documents":[{"name":"notes.pdf","pages":["Project overview","Project code: Juniper"]}]}`
	call := func(method, url, auth, key, data string, want int) string {
		t.Helper()
		rec := runRequest(router, method, url, auth, key, data)
		if rec.Code != want {
			t.Fatalf("%s %d %s", url, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	t.Run("catalog consent", func(t *testing.T) {
		if _, err := tx.Exec(ctx, "SAVEPOINT catalog_test"); err != nil {
			t.Fatal(err)
		}
		defer tx.Exec(ctx, "ROLLBACK TO catalog_test")
		row, e := q.CreateAgent(ctx, db.CreateAgentParams{UserID: owner, Name: "Senior Code Reviewer", Instructions: "Review", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 4, MaxToolCalls: 8, TimeoutSeconds: 120, TokenBudget: 8192})
		if e != nil {
			t.Fatal(e)
		}
		route := "/v1/agents/" + row.ID.String() + "/chats"
		const key = "catalog-consent-123456"
		payload := `{"thread":"11111111-1111-4111-8111-111111111111","task":"Review","allowGroq":true,"skipKnowledge":true}`
		call("POST", route, token, key, strings.Replace(payload, "true}", "false}", 1), 400)
		call("POST", route, token, key, payload, 202)
		call("POST", route, token, key, strings.Replace(payload, "true,", "false,", 1), 409)
		var ok bool
		if e := tx.QueryRow(ctx, "SELECT input->>'fallback'='preferred' AND agent_snapshot->'profile'->>'temperature'='0.2' AND agent_snapshot->'limits'->>'max_tool_calls'='0' FROM agent_runs WHERE agent_id=$1", row.ID).Scan(&ok); e != nil || !ok {
			t.Fatal(e)
		}
		runs := strings.TrimSuffix(route, "/chats") + "/runs"
		for i := 0; i < 2; i++ {
			call("POST", runs, token, "catalog-route-replay", `{"task":"Review code","allowGroq":true}`, 202)
		}
		call("POST", runs, token, "catalog-route-replay", `{"task":"Review code"}`, 409)
		call("POST", runs, token, "context", `{"task":"Review code","allowGroq":true,"context":{"secret":"test"}}`, 400)
	})
	researchPath := strings.TrimSuffix(path, "/chats") + "/research"
	call("POST", researchPath, token, "", `{"query":""}`, 400)
	if os.Getenv("TEST_WEB") == "1" {
		var found struct {
			ID     string
			Items  []webSource
			Failed []string
		}
		if err := json.Unmarshal([]byte(call("POST", researchPath, token, "", `{"query":"PostgreSQL"}`, 200)), &found); err != nil || len(found.Items) < 2 {
			t.Fatal("search unavailable", found.Failed, err)
		}
		t.Log("unavailable", found.Failed)
		for _, item := range found.Items {
			t.Log(item.Publisher, item.Kind, len(item.Text))
		}
		body = `{"thread":"` + thread + `","task":"Compare the project information about PostgreSQL from the sources. Cite each source.","research":{"id":"` + found.ID + `","picks":[0,1]}}`
	}
	kb := strings.TrimSuffix(path, "/chats") + "/knowledge"
	const upload = `{"documents":[{"name":"guide.pdf","pages":["Introduction","Project code: Juniper"]}]}`
	var list struct{ Items []struct{ ID string } }
	if json.Unmarshal([]byte(call("POST", kb, token, "", upload, 200)), &list) != nil || len(list.Items) != 1 {
		t.Fatal("library")
	}
	call("POST", kb, token, "", upload, 409)
	rag := os.Getenv("TEST_KNOWLEDGE") == "1"
	if rag {
		body = `{"thread":"` + thread + `","task":"What is the project code? Cite the source."}`
	}
	specialist, err := q.CreateAgent(ctx, db.CreateAgentParams{UserID: owner, Name: "Reviewer", Instructions: "Find the project code in your references and state it explicitly.", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 2, TimeoutSeconds: 60, TokenBudget: 8192})
	if err != nil {
		t.Fatal(err)
	}
	author, err := q.CreateAgent(ctx, db.CreateAgentParams{UserID: owner, Name: "Writer", Instructions: "Draft a concise response based on the evidence.", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 2, TimeoutSeconds: 60, TokenBudget: 8192})
	if err != nil {
		t.Fatal(err)
	}
	workflows := strings.TrimSuffix(path, "/chats") + "/workflows"
	definition := `{"name":"Editorial","author":"` + author.ID.String() + `","reviewer":"` + specialist.ID.String() + `"}`
	call("POST", workflows, token, "", strings.Replace(definition, author.ID.String(), specialist.ID.String(), 1), 400)
	var saved struct{ Created string }
	if json.Unmarshal([]byte(call("POST", workflows, token, "", definition, 200)), &saved) != nil || saved.Created == "" {
		t.Fatal("workflow creation")
	}
	call("POST", workflows, token, "", definition, 409)
	if !strings.Contains(call("GET", workflows, token, "", "", 200), "Editorial") {
		t.Fatal("saved workflow")
	}
	teamBody := `{"thread":"` + thread + `","task":"Example project","team":["` + specialist.ID.String() + `"]}`
	call("POST", path, token, "bad", strings.Replace(teamBody, specialist.ID.String(), agent.ID.String(), 1), 400)
	call("POST", path, token, "bad", strings.Replace(teamBody, specialist.ID.String(), thread, 1), 404)
	collaboration := os.Getenv("TEST_TEAM") == "1"
	if collaboration {
		call("POST", kb, token, "", `{"remove":"`+list.Items[0].ID+`"}`, 200)
		call("POST", "/v1/agents/"+specialist.ID.String()+"/knowledge", token, "", upload, 200)
		body = `{"thread":"` + thread + `","task":"What is the project code according to the reviewer?","team":["` + specialist.ID.String() + `"]}`
	}
	flow := os.Getenv("TEST_WORKFLOW") == "1"
	flowBody := `{"thread":"` + thread + `","task":"State the project code from the supplied guide in one sentence.","workflowID":"` + saved.Created + `"}`
	if flow {
		body = flowBody
	}
	first := call("POST", path, token, "a", body, 202)
	call("POST", workflows, token, "", `{"remove":"`+saved.Created+`"}`, 200)
	if !flow {
		call("POST", path, token, "a", flowBody, 409)
	}
	if !collaboration && os.Getenv("TEST_WEB") != "1" {
		call("POST", path, token, "a", teamBody, 409)
	}
	call("POST", path, token, "a", strings.Replace(body, "project", "different", 1), 409)
	call("POST", kb, token, "", strings.Replace(upload, "guide.pdf", "../bad.exe", 1), 400)
	if call("POST", path, token, "a", body, 202) != first {
		t.Fatal("duplicate")
	}
	call("POST", path, token, "b", body, 409)
	call("GET", path, token, "", "", 200)
	call("GET", path+"?thread="+thread, token, "", "", 200)
	call("GET", path, "", "", "", 401)
	var other pgtype.UUID
	if err := tx.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES(gen_random_uuid()::text,'disabled') RETURNING id").Scan(&other); err != nil {
		t.Fatal(err)
	}
	second := secret("aos_s_")
	if _, err := q.StartSession(ctx, db.StartSessionParams{UserID: other, TokenHash: digest(second)}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(call("GET", path+"?thread="+thread, second, "", "", 200), "Test my chat") {
		t.Fatal("cross-account transcript")
	}
	call("GET", kb, second, "", "", 404)
	call("GET", workflows, second, "", "", 404)
	call("POST", path, second, "other", body, 404)
	var output struct {
		Run string `json:"run_id"`
	}
	json.Unmarshal([]byte(first), &output)
	call("GET", "/v1/runs/"+output.Run+"/chat", second, "", "", 404)
	if os.Getenv("TEST_CHAT_QWEN") == "1" {
		// Only exercise a fresh queue. Test work is uncommitted and invisible to other workers.
		var idle bool
		if err := tx.QueryRow(ctx, "SELECT NOT EXISTS(SELECT 1 FROM jobs WHERE status IN ('queued','retry_wait') AND run_id<>$1)", output.Run).Scan(&idle); err != nil || !idle {
			t.Fatal("requires idle test queue")
		}
		server := httptest.NewServer(router)
		defer server.Close()
		c, cancel := context.WithTimeout(ctx, 80*time.Second)
		defer cancel()
		cmd := exec.CommandContext(c, ".venv/Scripts/python.exe", "-m", "gateway.run", "--port", strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port))
		cmd.Dir = "../worker"
		cmd.Env = []string{"AGENTOS_WORKER_TOKEN=" + worker, "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir()}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
		stream := call("GET", "/v1/runs/"+output.Run+"/chat", token, "", "", 200)
		var final struct {
			Status, Answer string
			Notes          []string
			Team           []string
		}
		if json.Unmarshal([]byte(stream), &final) != nil || final.Status != "completed" || (os.Getenv("TEST_WEB") != "1" && !strings.Contains(strings.ToLower(final.Answer), "juniper")) {
			t.Fatal(stream)
		}
		if collaboration && (len(final.Team) != 1 || final.Team[0] != "Reviewer" || len(final.Notes) != 1 || !strings.Contains(strings.ToLower(final.Notes[0]), "juniper")) {
			t.Fatal(stream)
		}
		if flow && (len(final.Notes) != 2 || !strings.Contains(stream, "Editorial")) {
			t.Fatal(stream)
		}
		if os.Getenv("TEST_WEB") == "1" {
			t.Log(final.Answer)
			if !strings.Contains(final.Answer, "[W") {
				t.Fatal("missing citation")
			}
		}
		if rag || collaboration || flow {
			t.Log(final.Answer)
		}
		t.Log("Local Qwen job completed through authenticated chat API")
		return
	}
	var job string
	if err := tx.QueryRow(ctx, `UPDATE jobs SET worker_id='tester',status='running',fencing_token=1,lease_until=now()+interval '30 seconds',active_since=now() WHERE run_id=$1 RETURNING id::text`, output.Run).Scan(&job); err != nil {
		t.Fatal(err)
	}
	draft := "/internal/jobs/" + job + "/draft"
	call("POST", draft, worker, "", `{"worker_id":"tester","fencing_token":2,"draft":"wrong"}`, 409)
	call("POST", draft, worker, "", `{"worker_id":"tester","fencing_token":1,"draft":"right"}`, 204)
	if _, err := tx.Exec(ctx, `UPDATE agent_runs SET status='completed',result='{"answer":"saved"}' WHERE id=$1`, output.Run); err != nil {
		t.Fatal(err)
	}
	call("POST", path, token, "c", `{"parent":"`+output.Run+`","thread":"`+thread+`","task":"Explain it"}`, 202)
	var rid pgtype.UUID
	var raw []byte
	if err := tx.QueryRow(ctx, "SELECT id,input FROM agent_runs WHERE user_id=$1 AND idempotency_key='chat:c'", owner).Scan(&rid, &raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "Juniper") {
		t.Fatal("duplicated document")
	}
	hydrated, err := hydrateDocuments(ctx, tx, rid, raw)
	if err != nil || !strings.Contains(string(hydrated), "Juniper") {
		t.Fatal("missing attachment", err)
	}
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT input->'context'->'history'->0->>'answer'='saved' FROM agent_runs WHERE user_id=$1 AND idempotency_key='chat:c'`, owner).Scan(&ok); err != nil || !ok {
		t.Fatal("context", err)
	}
	const another = "98c7d485-aaa1-4c4b-b22b-46f8369dbd65"
	call("POST", path, token, "kb", `{"thread":"`+another+`","task":"project code"}`, 202)
	if !strings.Contains(call("GET", path+"?thread="+another, token, "", "", 200), "Juniper") {
		t.Fatal("missing evidence")
	}
	call("POST", kb, token, "", `{"remove":"`+list.Items[0].ID+`"}`, 200)
	evidence, err := searchKnowledge(ctx, tx, agent.ID, "project")
	if err != nil || len(evidence) != 0 {
		t.Fatal("removed knowledge", err)
	}
}
