package main

import (
	"agentos.local/api/internal/db"
	"bytes"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Chat history is session-only. A run-reading key must not reveal prompts or replies.
func (a *authAPI) chats(w http.ResponseWriter, r *http.Request, p principal) {
	agent, ok := agentID(w, r)
	if !ok {
		return
	}
	var thread pgtype.UUID
	q := r.URL.Query()
	if q.Has("thread") && thread.Scan(q.Get("thread")) != nil {
		reject(w, 400)
		return
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	if offset < 0 || offset > 1000000 {
		reject(w, 400)
		return
	}
	const list = `SELECT jsonb_build_object('id',thread_id,'title',(array_agg(left(r.input->>'task',72) ORDER BY t.position))[1],
 'updated',max(r.created_at)) FROM chat_turns t JOIN agent_runs r ON r.id=t.run_id
 WHERE r.user_id=$1 AND r.agent_id=$2 GROUP BY thread_id ORDER BY max(t.position) DESC LIMIT 41 OFFSET $3`
	const history = `SELECT jsonb_build_object('id',r.id,'task',r.input->>'task','status',r.status,'created',r.created_at,
 'provider',(SELECT s.payload->>'provider' FROM run_steps s WHERE s.run_id=r.id AND s.kind='model_started' ORDER BY s.sequence DESC LIMIT 1),
 'answer',CASE WHEN r.status='completed' THEN r.result->>'answer' WHEN r.status='running' AND t.fence=j.fencing_token THEN t.draft END,
 'web',r.input->'context'->'web','workflowName',r.input->'context'->'workflowName','team',r.input->'context'->'teamNames',
 'notes',CASE WHEN r.input->'context' ? 'teamNames' THEN (SELECT jsonb_agg(s.payload->>'answer' ORDER BY s.sequence) FROM run_steps s WHERE s.run_id=r.id AND s.kind='revision') END,
 'evidence',r.input->'context'->'evidence','files',r.input->'context'->'files','error',r.result->>'error') FROM chat_turns t JOIN agent_runs r ON r.id=t.run_id JOIN jobs j ON j.run_id=r.id
 WHERE r.user_id=$1 AND r.agent_id=$2 AND t.thread_id=$4 ORDER BY t.position DESC LIMIT 41 OFFSET $3`
	query := list
	args := []any{p.owner, agent, offset}
	if thread.Valid {
		query = history
		args = append(args, thread)
	}
	rows, err := a.store.Query(r.Context(), query, args...)
	if err != nil {
		reject(w, 503)
		return
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var item []byte
		if rows.Scan(&item) != nil {
			reject(w, 503)
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"items": items[:min(len(items), 40)], "more": len(items) > 40})
}

func (a *authAPI) sendChat(w http.ResponseWriter, r *http.Request, p principal) {
	agent, ok := agentID(w, r)
	if !ok {
		return
	}
	var in chatSubmission
	if !decodeBounded(w, r, &in, 1024*1024) {
		return
	}
	a.queueChat(w, r, p, agent, in, r.Header.Values("Idempotency-Key"), false)
}

type chatSubmission struct {
	routeLabel    string
	Thread        string
	Task          string
	Parent        string
	Documents     []attachment
	SkipKnowledge bool
	AllowGroq     bool
	Team          []string
	WorkflowID    string
	Research      *researchSelection
}

func (a *authAPI) queueChat(w http.ResponseWriter, r *http.Request, p principal, agent pgtype.UUID, in chatSubmission, keys []string, voice bool) {
	if in.AllowGroq && (voice || p.sessionHash == nil || !in.SkipKnowledge || len(in.Documents) > 0 || in.Research != nil || len(in.Team) > 0 || in.WorkflowID != "") {
		reject(w, 400)
		return
	}
	if in.Research != nil && (!in.Research.valid() || len(in.Team) > 0 || in.WorkflowID != "" || len(in.Documents) > 0) {
		reject(w, 400)
		return
	}
	research, _ := json.Marshal(in.Research)
	if !validAttachments(in.Documents) {
		reject(w, 400)
		return
	}
	if len(in.Documents) == 0 {
		in.Documents = nil
	}
	if len(in.Team) > 2 || (in.WorkflowID != "" && (!validWorkflowID(in.WorkflowID) || len(in.Team) > 0)) {
		reject(w, 400)
		return
	}
	seen := map[string]bool{agent.String(): true}
	for _, member := range in.Team {
		var uid pgtype.UUID
		if uid.Scan(member) != nil || !uid.Valid || uid.String() != member || seen[member] {
			reject(w, 400)
			return
		}
		seen[member] = true
	}
	if len(in.Team) == 0 {
		in.Team = nil
	}
	ids, _ := json.Marshal(in.Team)
	uploads, _ := json.Marshal(in.Documents)
	var thread pgtype.UUID
	in.Task = strings.TrimSpace(in.Task)

	if thread.Scan(in.Thread) != nil || len(keys) != 1 || !keyPattern.MatchString(keys[0]) || len(keys[0]) > 120 || in.Task == "" || len(in.Task) > 2400 || strings.ContainsRune(in.Task, 0) {
		reject(w, 400)
		return
	}
	key := "chat:" + keys[0]
	if voice {
		key = "voice:" + keys[0]
	}
	ctx := r.Context()
	var id pgtype.UUID
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		// Serialize submissions even when the thread has no rows yet.
		var locked pgtype.UUID
		var agentName string
		if err := tx.QueryRow(ctx, "SELECT id,name FROM agents WHERE user_id=$1 AND id=$2 AND archived_at IS NULL FOR UPDATE", p.owner, agent).Scan(&locked, &agentName); err != nil {
			return err
		}
		var matches bool
		err := tx.QueryRow(ctx, `SELECT r.id,coalesce(t.thread_id=$3 AND r.agent_id=$4 AND r.input->>'task'=$5 AND (r.input->'context' ? 'allowGroq')=$11
 AND coalesce(r.input->'context'->'documents','null'::jsonb)=$6::jsonb AND (r.input->'context' ? 'skipKnowledge')=$7 AND coalesce(r.input->'context'->>'workflowID','')=$9
 AND coalesce(r.input->'context'->'research','null'::jsonb)=$10::jsonb AND ($9<>'' OR coalesce(r.input->'context'->'teamIDs','null'::jsonb)=$8::jsonb),false)
 FROM agent_runs r LEFT JOIN chat_turns t ON t.run_id=r.id WHERE r.user_id=$1 AND r.idempotency_key=$2`, p.owner, key, thread, agent, in.Task, uploads, in.SkipKnowledge, ids, in.WorkflowID, research, in.AllowGroq).Scan(&id, &matches)
		if err == nil {
			if !matches {
				return errKeyConflict
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT r.id::text,r.status,r.input->>'task',coalesce(r.result->>'answer',''),
 CASE WHEN r.input->'context' ? 'documents' THEN r.id::text ELSE coalesce(r.input->'context'->>'source','') END,
 r.input->'context'->'files',(r.input->'context' ? 'evidence' OR r.input->'context' ? 'web') FROM chat_turns t JOIN agent_runs r ON r.id=t.run_id
 WHERE r.user_id=$1 AND r.agent_id=$2 AND t.thread_id=$3 ORDER BY t.position DESC LIMIT 12`, p.owner, agent, thread)
		if err != nil {
			return err
		}
		defer rows.Close()
		prior := []speechTurn{}
		latest := ""
		var source string
		var names []byte
		var hadKnowledge bool
		for rows.Next() {
			var rid, status string
			var turn speechTurn
			var origin string
			var files []byte
			var usedKnowledge bool
			if err := rows.Scan(&rid, &status, &turn.Question, &turn.Answer, &origin, &files, &usedKnowledge); err != nil {
				return err
			}
			if latest == "" {
				latest = rid
				hadKnowledge = usedKnowledge
				source, names = origin, files
				if status != "completed" && status != "failed" && status != "cancelled" {
					return errKeyConflict
				}
			}
			if usedKnowledge == hadKnowledge && origin == source && status == "completed" && turn.Answer != "" && len(prior) < 6 {
				prior = append(prior, turn)
			}
		}
		if rows.Err() != nil {
			return rows.Err()
		}
		if latest != in.Parent {
			return errKeyConflict
		}
		request := runInput{Task: in.Task, Context: map[string]json.RawMessage{}}
		if in.Research != nil {
			if source != "" {
				return errKeyConflict
			}
			items, err := loadResearch(ctx, tx, agent, *in.Research)
			if err != nil {
				return err
			}
			request.Context["research"] = research
			request.Context["web"] = items
			request.documentMode = true
			prior = nil
		} else if len(in.Documents) > 0 {
			prior = nil
			labels := []string{}
			for _, file := range in.Documents {
				labels = append(labels, file.Name)
			}
			request.Context["documents"] = uploads
			request.Context["files"], _ = json.Marshal(labels)
			request.documentMode = true
		} else if source != "" {
			request.Context["source"], _ = json.Marshal(source)
			request.Context["files"] = names
			request.documentMode = true
		}
		if in.AllowGroq {
			pref := profileFor(agentName)
			if request.documentMode || (pref.Route != "auto" && pref.Route != "groq") {
				return errFallback
			}
			request.Context["allowGroq"] = json.RawMessage("true")
			request.documentMode = true
			if pref.preferGroq(in.Task) {
				request.Fallback = "preferred"
			}
			prior = nil
		}
		if in.SkipKnowledge {
			request.Context["skipKnowledge"] = json.RawMessage("true")
		}
		if !request.documentMode && !in.SkipKnowledge {
			query := in.Task
			if len(prior) > 0 && len(query) < 80 {
				query += " " + prior[0].Question
			}
			evidence, err := searchKnowledge(ctx, tx, agent, query)
			if err != nil {
				return err
			}
			if len(evidence) > 0 {
				request.Context["evidence"] = evidence
				request.documentMode = true
			}
		}
		if in.WorkflowID != "" {
			var name, author, reviewer string
			if err := tx.QueryRow(ctx, "SELECT name,author::text,reviewer::text FROM review_workflows WHERE lead=$1 AND id=$2", agent, in.WorkflowID).Scan(&name, &author, &reviewer); err != nil {
				return err
			}
			in.Team = []string{author, reviewer}
			ids, _ = json.Marshal(in.Team)
			request.Context["workflowID"], _ = json.Marshal(in.WorkflowID)
			request.Context["workflowName"], _ = json.Marshal(name)
		}
		if len(in.Team) > 0 {
			var iterations int
			if err := tx.QueryRow(ctx, "SELECT max_iterations FROM agents WHERE id=$1", agent).Scan(&iterations); err != nil {
				return err
			}
			if len(in.Team) >= iterations {
				return errKeyConflict
			}
			members := []map[string]any{}
			labels := []string{}
			for _, member := range in.Team {
				var name, instructions string
				var budget, timeout int
				if err := tx.QueryRow(ctx, "SELECT name,instructions,token_budget,timeout_seconds FROM agents WHERE id=$1 AND user_id=$2 AND archived_at IS NULL", member, p.owner).Scan(&name, &instructions, &budget, &timeout); err != nil {
					return err
				}
				profile := map[string]any{"name": name, "instructions": instructions, "budget": budget, "timeout": timeout}
				if !in.SkipKnowledge {
					var specialist pgtype.UUID
					specialist.Scan(member)
					raw, err := searchKnowledge(ctx, tx, specialist, in.Task)
					if err != nil {
						return err
					}
					if len(raw) > 0 {
						var parts []json.RawMessage
						if err := json.Unmarshal(raw, &parts); err != nil {
							return err
						}
						profile["sources"] = parts[:min(2, len(parts))]
					}
				}
				if pref := profileFor(name); pref.Route != "" {
					profile["profile"] = pref
				}
				members = append(members, profile)
				labels = append(labels, name)
			}
			request.Context["teamIDs"] = ids
			request.Context["teamNames"], _ = json.Marshal(labels)
			request.Context["team"], _ = json.Marshal(members)
			request.documentMode = true
		}
		if voice {
			request.documentMode = true
			request.Context["voice"] = json.RawMessage("true")
		}
		if hadKnowledge != (request.Context["evidence"] != nil) {
			prior = nil
		}
		if len(prior) > 0 {
			request.Context["history"], _ = json.Marshal(prior)
		}
		raw, err := json.Marshal(struct {
			runInput
			Chat bool `json:"chat"`
		}{request, true})
		if err != nil {
			return err
		}
		run, err := enqueueRun(ctx, a.q.WithTx(tx), p.actor(), request, db.InsertRunParams{UserID: p.owner, AgentID: agent, IdempotencyKey: pgtype.Text{String: key, Valid: true}, Input: raw})
		if err != nil {
			return err
		}
		id = run.ID
		_, err = tx.Exec(ctx, "INSERT INTO chat_turns(run_id,thread_id) VALUES($1,$2)", id, thread)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		reject(w, 404)
	case errors.Is(err, errFallback):
		reject(w, 400)
	case errors.Is(err, errKeyConflict):
		reject(w, 409)
	case err != nil:
		reject(w, 503)
	default:
		respond(w, 202, map[string]any{"run_id": id, "route": in.routeLabel})
	}
}

func (a *authAPI) draftChat(w http.ResponseWriter, r *http.Request) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	var in struct {
		Worker string `json:"worker_id"`
		Fence  int64  `json:"fencing_token"`
		Draft  string `json:"draft"`
	}
	if !decodeBounded(w, r, &in, 24576) {
		return
	}
	if !workerName.MatchString(in.Worker) || in.Fence < 1 || strings.ContainsRune(in.Draft, 0) || len([]rune(in.Draft)) > 3000 {
		reject(w, 400)
		return
	}
	tag, err := a.store.Exec(r.Context(), `UPDATE chat_turns t SET draft=$4,fence=$3 FROM jobs j WHERE j.id=$1 AND t.run_id=j.run_id
 AND j.worker_id=$2 AND j.fencing_token=$3 AND j.status='running' AND j.lease_until>clock_timestamp()`, id, in.Worker, in.Fence, in.Draft)
	if err != nil {
		reject(w, 503)
		return
	}
	if tag.RowsAffected() != 1 {
		reject(w, 409)
		return
	}
	w.WriteHeader(204)
}

// Like the other live endpoints, rotate before the five-second auth deadline.
// A reconnect always gets a complete snapshot, never a duplicated text delta.
func (a *authAPI) chatStream(w http.ResponseWriter, r *http.Request, p principal) {
	id, ok := agentID(w, r)
	if !ok {
		return
	}
	tick := time.NewTicker(160 * time.Millisecond)
	defer tick.Stop()
	end := time.NewTimer(4 * time.Second)
	defer end.Stop()
	var prev []byte
	for {
		var status string
		var frame []byte
		err := a.store.QueryRow(r.Context(), `SELECT r.status,jsonb_build_object('id',r.id,'status',r.status,'task',r.input->>'task','created',r.created_at,
 'provider',(SELECT s.payload->>'provider' FROM run_steps s WHERE s.run_id=r.id AND s.kind='model_started' ORDER BY s.sequence DESC LIMIT 1),
 'answer',CASE WHEN r.status='completed' THEN r.result->>'answer' WHEN r.status='running' AND t.fence=j.fencing_token THEN t.draft END,
 'web',r.input->'context'->'web','workflowName',r.input->'context'->'workflowName','team',r.input->'context'->'teamNames',
 'notes',CASE WHEN r.input->'context' ? 'teamNames' THEN (SELECT jsonb_agg(s.payload->>'answer' ORDER BY s.sequence) FROM run_steps s WHERE s.run_id=r.id AND s.kind='revision') END,
 'evidence',r.input->'context'->'evidence','files',r.input->'context'->'files','error',r.result->>'error') FROM agent_runs r JOIN chat_turns t ON t.run_id=r.id JOIN jobs j ON j.run_id=r.id
 WHERE r.id=$1 AND r.user_id=$2`, id, p.owner).Scan(&status, &frame)
		if err != nil {
			if prev == nil {
				if errors.Is(err, pgx.ErrNoRows) {
					reject(w, 404)
				} else {
					reject(w, 503)
				}
			}
			return
		}
		if prev == nil {
			w.Header().Set("Content-Type", "application/x-ndjson")
			w.Header().Set("Cache-Control", "no-store, no-transform")
		}
		if !bytes.Equal(frame, prev) {
			if _, err = w.Write(append(frame, '\n')); err != nil {
				return
			}
			if http.NewResponseController(w).Flush() != nil {
				return
			}
			prev = frame
		}
		if status == "completed" || status == "failed" || status == "cancelled" {
			return
		}
		select {
		case <-tick.C:
		case <-end.C:
			return
		case <-r.Context().Done():
			return
		}
	}
}
