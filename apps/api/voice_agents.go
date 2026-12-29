package main

import (
	"agentos.local/api/internal/db"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type voiceSchedulePlan struct {
	session  []byte
	ticket   string
	expires  time.Time
	schedule scheduleInput
}
type voiceAgentInput struct {
	Automatic                                  bool
	Command, RequestID, Previous, Poll, Ticket string
}
type voiceTarget struct{ Agent, Name, Flow string }

func voiceAnswer(w http.ResponseWriter, text string) {
	respond(w, 200, map[string]string{"answer": text})
}

func voiceName(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}
func voiceMatch(text string, targets []voiceTarget) (voiceTarget, string, bool) {
	words := strings.Fields(text)
	best := -1
	ambiguous := false
	var chosen voiceTarget
	for _, t := range targets {
		name := voiceName(t.Name)
		aliases := []string{name}
		if t.Flow == "" {
			switch name {
			case "personalinterviewcoach":
				aliases = append(aliases, "interviewcoach")
			case "seniorcodereviewer":
				aliases = append(aliases, "codereviewer")
			case "sqlexpert":
				aliases = append(aliases, "sequelexpert")
			case "dsamentor":
				aliases = append(aliases, "datastructuresandalgorithmsmentor")
			}
		}
		prefix := ""
		for i, word := range words {
			prefix += voiceName(word)
			if len(prefix) > 120 {
				break
			}
			for _, alias := range aliases {
				if prefix == "" || prefix != alias {
					continue
				}
				if i > best {
					chosen = t
					best = i
					ambiguous = false
				} else if i == best && chosen != t {
					ambiguous = true
				}
			}
		}
	}
	if best < 0 || ambiguous {
		return voiceTarget{}, "", false
	}
	return chosen, strings.TrimSpace(strings.Join(words[best+1:], " ")), true
}

var openAgent = regexp.MustCompile(`(?i)^(?:hey jarvis[, ]+)?(?:please )?(?:open|launch|bring up|pull up) (.+)$`)

var agentQualifier = regexp.MustCompile(`(?i)^(?:my |the )?(?:agent ?os agent |agent )?`)
var agentSuffix = regexp.MustCompile(`(?i)(?: agent)?(?: in agent ?os)?$`)

func (a *authAPI) agentShortcut(ctx context.Context, p principal, command string) (desktopAction, bool, error) {
	if len(command) > 512 {
		return desktopAction{}, false, nil
	}
	browser, phrase := browserChoice(strings.TrimRight(strings.TrimSpace(command), "?! ."))
	match := openAgent.FindStringSubmatch(phrase)
	if match == nil {
		return desktopAction{}, false, nil
	}
	rows, err := a.q.ListAgents(ctx, db.ListAgentsParams{UserID: p.owner, Limit: 101})
	if err != nil {
		return desktopAction{}, false, err
	}
	if len(rows) > 100 {
		return desktopAction{}, false, nil
	}
	targets := make([]voiceTarget, 0, len(rows))
	for _, row := range rows {
		targets = append(targets, voiceTarget{Agent: row.ID.String(), Name: row.Name})
	}
	target, rest, ok := voiceMatch(match[1], targets)
	if !ok || rest != "" {
		label := agentQualifier.ReplaceAllString(match[1], "")
		label = agentSuffix.ReplaceAllString(label, "")
		target, rest, ok = voiceMatch(label, targets)
		if !ok || rest != "" {
			return desktopAction{}, false, nil
		}
	}
	app := "Brave"
	if browser == "chrome" {
		app = "Chrome"
	}
	return desktopAction{App: app, URL: "http://127.0.0.1:5173/#agent=" + target.Agent}, true, nil
}

var voiceAsk = regexp.MustCompile(`(?i)^(?:ask|talk to|speak to|message|consult) (?:my |the )?(?:agent )?(.+)$`)
var voiceRun = regexp.MustCompile(`(?i)^(?:run|start|execute) (?:my |the )?(?:workflow )?(.+)$`)
var voiceFollow = regexp.MustCompile(`(?i)^(?:follow up(?: with (?:that|the) agent)?|ask (?:it|them|that agent|again))[, :]+(.+)$`)
var voiceJoin = regexp.MustCompile(`(?i)^(?:workflow[, :]*)?(?:(?:to|for|about|with|and|on) +)?`)
var voiceReport = regexp.MustCompile(`(?i)^(?:read|play|check|summarize|tell me|give me|show me)(?: out)?(?: me)?(?: my| the)?(?: latest| last| today['’]?s| last week['’]?s)? (agent report|report|tech news|technology news|news|technology briefing|tech briefing|job opportunities|jobs|job|interview|interview practice|interview questions|learning|weekly learning|weekly)(?: report| briefing| digest| updates?)?(?: (?:for|about|on) (.+))?$`)
var voiceSchedule = regexp.MustCompile(`(?i)^schedule (?:my |a |an )?(?:daily |weekly )?(tech news|technology news|news|technology briefing|jobs|job alerts|remote jobs|job search|interview questions|interview practice|learning report)(?: (?:on|for|about) (.+?))? (every day|daily|every morning|every evening|every sunday|every monday|every tuesday|every wednesday|every thursday|every friday|every saturday)(?: at ([a-z]+|[0-9]{1,2})(?::([0-9]{2}))? *(a\.?m\.?|p\.?m\.?)?)?(?: (?:with|using) (?:my |the )?(.+))?$`)

func voiceKind(label string) string {
	switch {
	case strings.Contains(label, "job"):
		return "jobs"
	case strings.Contains(label, "interview"):
		return "interview"
	case strings.Contains(label, "learning") || label == "weekly":
		return "learning"
	case strings.Contains(label, "news") || strings.Contains(label, "briefing"):
		return "news"
	}
	return ""
}

func parseVoiceSchedule(text string, targets []voiceTarget) (scheduleInput, string) {
	m := voiceSchedule.FindStringSubmatch(strings.ToLower(strings.ReplaceAll(text, ", ", " ")))
	if m == nil {
		return scheduleInput{}, "Try schedule interview practice for SQL every day at 6 PM with DSA Mentor."
	}
	kind := voiceKind(m[1])
	topic := m[2]
	if topic == "" {
		topic = map[string]string{"jobs": "software engineer", "news": "technology", "interview": "software engineering", "learning": "weekly progress"}[kind]
	}
	name := m[7]
	if name == "" {
		name = map[string]string{"jobs": "Personal Interview Coach", "interview": "Personal Interview Coach", "news": "Learning Assistant", "learning": "Learning Assistant"}[kind]
	}
	target, rest, ok := voiceMatch(name, targets)
	if m[7] == "" && len(targets) == 1 {
		target = targets[0]
		rest = ""
		ok = true
	}
	if !ok || rest != "" {
		return scheduleInput{}, "Please repeat the schedule and end with the agent name, for example, with DSA Mentor."
	}
	day := -1
	for i := 0; i < 7; i++ {
		if m[3] == "every "+strings.ToLower(time.Weekday(i).String()) {
			day = i
		}
	}
	if kind == "learning" && day < 0 {
		return scheduleInput{}, "Choose a weekday for the learning report, for example every Sunday at 6 PM."
	}
	h, err := strconv.Atoi(m[4])
	if err != nil {
		h = -1
		for i, v := range strings.Fields("one two three four five six seven eight nine ten eleven twelve") {
			if m[4] == v {
				h = i + 1
			}
		}
	}
	min, _ := strconv.Atoi(m[5])
	half := strings.ReplaceAll(m[6], ".", "")
	if m[4] == "" {
		h = 9
		if m[3] == "every evening" {
			h = 18
		}
	} else if half != "" && h >= 1 && h <= 12 {
		h %= 12
		if half == "pm" {
			h += 12
		}
	} else if half != "" || h < 0 || h > 23 || h <= 12 && m[5] == "" {
		return scheduleInput{}, "Please include AM or PM with the time."
	}
	if min > 59 || len(topic) > 160 || len(topic) < 2 {
		return scheduleInput{}, "Check the time and topic, then try again."
	}
	clock := fmt.Sprintf("%02d:%02d", h, min)
	repeat := "every day"
	if day >= 0 {
		repeat = "every " + time.Weekday(day).String()
	}
	extra := ""
	if kind == "news" {
		extra = " The topic goes to Google News."
	}
	if kind == "jobs" {
		extra = " The keyword goes to Remotive."
	}
	if kind == "learning" {
		extra = " This uses the agent's recent chat questions."
	}
	return scheduleInput{Action: "create", Agent: target.Agent, Kind: kind, Topic: topic, Zone: "Asia/Kolkata", Time: clock, Weekday: day},
		fmt.Sprintf("%s will prepare %s for %s %s at %s India time.%s Say confirm schedule, or cancel.", target.Name, m[1], topic, repeat, clock, extra)
}

func (a *authAPI) desktopAgents(w http.ResponseWriter, r *http.Request, p principal) {
	var in voiceAgentInput
	if !decodeBounded(w, r, &in, 8192) {
		return
	}
	ctx := r.Context()
	cmd := strings.TrimRight(strings.Join(strings.Fields(in.Command), " "), "!?., ")
	lower := strings.ToLower(cmd)
	if in.Poll != "" {
		if !validWorkflowID(in.Poll) || cmd != "" || in.Ticket != "" {
			reject(w, 400)
			return
		}
		var state, answer string
		err := a.store.QueryRow(ctx, `SELECT status,coalesce(result->>'answer','') FROM agent_runs WHERE user_id=$1 AND id=$2 AND input->'context'->>'voice'='true' AND idempotency_key LIKE 'voice:%'`, p.owner, in.Poll).Scan(&state, &answer)
		if err != nil {
			voiceAnswer(w, "I couldn't find that voice request.")
			return
		}
		if state == "failed" || state == "cancelled" {
			answer = "The agent stopped before finishing. Check Runs in AgentOS."
		}
		if state != "completed" && state != "failed" && state != "cancelled" {
			answer = ""
		}
		respond(w, 200, map[string]string{"status": state, "answer": answer})
		return
	}
	if in.Ticket != "" {
		a.mu.Lock()
		plan := a.voicePlan
		if plan == nil || plan.ticket != in.Ticket || !bytes.Equal(plan.session, p.sessionHash) || !time.Now().Before(plan.expires) {
			a.mu.Unlock()
			voiceAnswer(w, "That confirmation expired. Nothing scheduled.")
			return
		}
		a.voicePlan = nil
		a.mu.Unlock()
		if lower != "confirm schedule" {
			voiceAnswer(w, "Schedule cancelled.")
			return
		}
		a.changeSchedule(w, r, p, plan.schedule, true)
		return
	}
	if cmd == "" || len(cmd) > 2400 || !validWorkflowID(in.RequestID) {
		reject(w, 400)
		return
	}
	if in.Automatic {
		a.automaticAgent(w, r, p, in, cmd)
		return
	}
	if m := voiceReport.FindStringSubmatch(lower); m != nil {
		var answer, topic, kind, created string
		err := a.store.QueryRow(ctx, `SELECT r.result->>'answer',s.topic,s.kind,to_char(h.created_at AT TIME ZONE s.zone,'FMMonth FMDD')
 FROM schedule_reports h JOIN agent_schedules s ON h.schedule_id=s.id JOIN agent_runs r ON r.id=h.run_id
 WHERE r.user_id=$1 AND NOT s.removed AND r.status='completed' AND ($2='' OR s.kind=$2)
 AND ($3='' OR strpos(lower(s.topic),$3)>0) AND (NOT $4 OR (h.created_at AT TIME ZONE s.zone)::date=(now() AT TIME ZONE s.zone)::date)
 ORDER BY h.created_at DESC LIMIT 1`, p.owner, voiceKind(m[1]), m[2], strings.Contains(lower, "today")).Scan(&answer, &topic, &kind, &created)
		if errors.Is(err, pgx.ErrNoRows) {
			voiceAnswer(w, "No matching completed report yet. You can check AgentOS Schedules.")
			return
		}
		if err != nil {
			reject(w, 503)
			return
		}
		voiceAnswer(w, fmt.Sprintf("%s report for %s, %s. %s", kind, topic, created, answer))
		return
	}
	if lower == "list my agent schedules" || lower == "list agent schedules" {
		var summary string
		err := a.store.QueryRow(ctx, `SELECT coalesce(string_agg(line,'. '),'No agent schedules yet') FROM (SELECT a.name||', '||s.kind||' for '||s.topic||case when s.paused then ' paused' else ' at '||s.clock_time||' '||s.zone end line FROM agent_schedules s JOIN agents a ON a.id=s.agent_id WHERE a.user_id=$1 AND NOT s.removed ORDER BY s.created_at DESC LIMIT 8) q`, p.owner).Scan(&summary)
		if err != nil {
			reject(w, 503)
			return
		}
		voiceAnswer(w, summary)
		return
	}
	if m := voiceFollow.FindStringSubmatch(cmd); m != nil {
		a.voiceContinuation(w, r, p, in, m[1])
		return
	}
	listAgents := lower == "list my agents" || lower == "list agents" || lower == "what agents do i have"
	listFlows := lower == "list my workflows" || lower == "list workflows" || lower == "what workflows do i have"
	run := voiceRun.FindStringSubmatch(cmd)
	query := "SELECT id::text,name,'' FROM agents WHERE user_id=$1 AND archived_at IS NULL ORDER BY name LIMIT 101"
	if run != nil || listFlows {
		query = `SELECT a.id::text,f.name,f.id::text FROM review_workflows f JOIN agents a ON f.lead=a.id WHERE a.user_id=$1 AND a.archived_at IS NULL ORDER BY f.name LIMIT 101`
	}
	rows, err := a.store.Query(ctx, query, p.owner)
	if err != nil {
		reject(w, 503)
		return
	}
	defer rows.Close()
	var targets []voiceTarget
	var names []string
	for rows.Next() {
		var t voiceTarget
		if rows.Scan(&t.Agent, &t.Name, &t.Flow) != nil {
			reject(w, 503)
			return
		}
		targets = append(targets, t)
		names = append(names, t.Name)
	}
	if rows.Err() != nil {
		reject(w, 503)
		return
	}
	if len(targets) == 0 {
		voiceAnswer(w, "I found no matches. Create an agent or save a workflow in AgentOS first.")
		return
	}
	if listAgents || listFlows {
		voiceAnswer(w, "I found "+strings.Join(names[:min(12, len(names))], ", ")+".")
		return
	}
	if len(targets) > 100 {
		voiceAnswer(w, "Too many matches. Choose one in AgentOS.")
		return
	}
	if strings.HasPrefix(lower, "schedule ") {
		schedule, answer := parseVoiceSchedule(cmd, targets)
		if schedule.Action == "" {
			voiceAnswer(w, answer)
			return
		}
		ticket := secret("schedule_")
		a.mu.Lock()
		a.voicePlan = &voiceSchedulePlan{p.sessionHash, ticket, time.Now().Add(90 * time.Second), schedule}
		a.mu.Unlock()
		respond(w, 200, map[string]string{"answer": answer, "ticket": ticket})
		return
	}
	m := voiceAsk.FindStringSubmatch(cmd)
	if run != nil {
		m = run
	}
	if m == nil {
		voiceAnswer(w, "Try list my agents, or list my workflows.")
		return
	}
	target, task, ok := voiceMatch(m[1], targets)
	if !ok {
		voiceAnswer(w, "I couldn't match a unique name. Try list my agents or list my workflows.")
		return
	}
	task = voiceJoin.ReplaceAllString(task, "")
	if task == "" && target.Flow != "" {
		task = "Produce the final deliverable for the " + target.Name + " workflow. Follow the assigned roles. State any assumptions and missing information."
	}
	if task == "" {
		voiceAnswer(w, "Include a question after the agent name.")
		return
	}
	var agent pgtype.UUID
	agent.Scan(target.Agent)
	a.queueChat(w, r, p, agent, chatSubmission{Task: task, Thread: in.RequestID, WorkflowID: target.Flow}, []string{in.RequestID}, true)
}

func (a *authAPI) voiceContinuation(w http.ResponseWriter, r *http.Request, p principal, in voiceAgentInput, task string) {
	ctx := r.Context()
	if !validWorkflowID(in.Previous) {
		voiceAnswer(w, "Ask an agent first, then say follow up.")
		return
	}
	var agent pgtype.UUID
	var thread string
	err := a.store.QueryRow(ctx, `SELECT r.agent_id,t.thread_id::text FROM chat_turns t JOIN agent_runs r ON t.run_id=r.id WHERE r.user_id=$1 AND r.id=$2 AND r.status='completed' AND r.idempotency_key LIKE 'voice:%' AND r.input->'context'->>'voice'='true'`, p.owner, in.Previous).Scan(&agent, &thread)
	if err != nil {
		voiceAnswer(w, "Ask an agent first to start a conversation.")
		return
	}
	a.queueChat(w, r, p, agent, chatSubmission{Task: task, Thread: thread, Parent: in.Previous}, []string{in.RequestID}, true)
	return
}
