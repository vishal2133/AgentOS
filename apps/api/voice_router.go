package main

import (
	"net/http"
	"regexp"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"
)

// Routing uses local metadata only. Candidates are loaded from the operator's
// active catalog on each request. No model can choose an ID or authorize a tool.
type assistantCandidate struct {
	voiceTarget
	instructions string
	roles        [3]string
}

func routePhrase(pattern string) *regexp.Regexp { return regexp.MustCompile(`\b(?:` + pattern + `)\b`) }

var (
	referBack       = routePhrase(`^(?:and |now |then )?(?:what is|what s|whats|what are|how does|why does|how do i|explain|compare|show me) (?:its|that|it|those|this|the same|the time complexity|the space complexity)|^(?:ask me another|ask me the next|my answer is|i would solve|give me feedback|was i right|is that correct|can you simplify|any other approach|another example)`)
	combinedIntent  = routePhrase(`and|then|along with|as well as|plus`)
	interviewIntent = routePhrase(`interviews?|interviewing|placements?|technical round|hiring round|behavioral questions?|behavioural questions?`)
	prepIntent      = routePhrase(`prepare|preparing|prep|preparation|ready|roadmap|plan|strategy|schedule|practice plan|study guide|training program`)
	mockIntent      = routePhrase(`mock|simulate|interview me|quiz me|ask me|interview questions?|practice questions?|conduct|take my interview`)
	algorithmIntent = routePhrase(`d s a|dsa|algorithms?|data structures?|dynamic programming|binary search|linked lists?|binary trees?|hash maps?|hash tables?|recursion|graphs?|shortest path|breadth first|depth first|bfs|dfs|sorting|arrays?|time complexity|space complexity|big o|sliding window|two pointers|backtracking|greedy algorithm|leetcode|leet code|quicksort|merge sort|knapsack|stacks?|queues?|heaps?|prefix tree|trie|fibonacci|competitive programming`)
	reviewIntent    = routePhrase(`code review|review (?:my |this |the )?(?:code|implementation|function|solution|pull request|program|snippet)|refactor|improve (?:my |this |the )?code|clean code|code quality|race conditions?|deadlocks?|concurrency|memory leaks?|optimi[sz]e (?:my |this |the )?(?:code|function|implementation)`)
	debugIntent     = routePhrase(`debug|debugging|stack trace|traceback|exception|runtime error|segmentation fault|compilation error|compiler error|fix (?:my |this |the )?(?:code|bug|error)|why (?:does|is) .*(?:crash|fail|failing|broken|not working)`)
	followIntent    = routePhrase(`^(?:and |now |then )?(?:why|how so|tell me more|go on|continue|what about|how about|try again|another one|next question|ask another|can you elaborate|elaborate|go deeper)$|^(?:and |now |then )?(?:show|give|tell|walk|write|provide) (?:me )?(?:another|an example|a simpler|a practical|a real|the code|the solution|the answer|a hint)|^(?:what about|how about|explain that|explain it|make it|make that|do it|do that|simplify it|expand on|rewrite it|give me more|go into more|in more detail|use python|use java|in python|in java|in c plus plus)`)
	noAutomatic     = routePhrase(`^(?:open|launch|play|pause|skip|search|schedule|remind|cancel|delete|send|email|turn off|turn on|stop|start a timer|good morning|good evening|good afternoon)`)
)

func normalizedRequest(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
}

func specialistScore(c assistantCandidate, text string) int {
	role := voiceName(c.Name)
	interview := interviewIntent.MatchString(text)
	prepare := prepIntent.MatchString(text)
	mock := mockIntent.MatchString(text)
	if c.Flow != "" {
		// Use the workflow's actual members when the user asks for multiple skills.
		if combinedIntent.MatchString(text) {
			matches := 0
			for _, name := range c.roles {
				if name != "" && specialistScore(assistantCandidate{voiceTarget: voiceTarget{Name: name}}, text) >= 70 {
					matches++
				}
			}
			if matches >= 2 {
				return 100 + matches
			}
		}
		if role == "placementpreparation" && interview && prepare && !mock {
			return 100
		}
		// A workflow needs planning intent or an explicit request for several stages.
		if !prepare && !strings.Contains(text, "review and") && !strings.Contains(text, "and review") {
			return 0
		}
	}
	if c.Flow == "" {
		switch role {
		case "personalinterviewcoach", "interviewcoach":
			if (interview && mock) || strings.Contains(text, "ask me technical questions") {
				return 95
			}
			if interview || strings.Contains(text, "mock technical round") {
				return 70
			}
		case "dsamentor":
			if algorithmIntent.MatchString(text) {
				return 80
			}
		case "seniorcodereviewer", "codereviewer":
			if reviewIntent.MatchString(text) {
				return 93
			}
			if debugIntent.MatchString(text) {
				return 73
			}
		case "debuggingassistant":
			if debugIntent.MatchString(text) {
				return 96
			}
		case "sqlexpert":
			if phraseSQL.MatchString(text) {
				return 87
			}
		case "resumereviewer":
			if resumeIntent.MatchString(text) {
				return 88
			}
		case "systemdesignarchitect":
			if designIntent.MatchString(text) {
				return 85
			}
		case "documentationwriter":
			if docsIntent.MatchString(text) {
				return 80
			}
		case "projectplanner":
			if prepare && strings.Contains(text, "project") {
				return 78
			}
		case "learningassistant":
			if strings.Contains(text, "study plan") || strings.Contains(text, "quiz me") {
				return 66
			}
		}
	}
	// Match custom roles on distinctive terms, never broad words such as "help".
	tokens := func(s string) map[string]bool {
		found := map[string]bool{}
		for _, w := range strings.Fields(normalizedRequest(s)) {
			if len(w) < 4 || ignoredRouteWord[w] {
				continue
			}
			found[strings.TrimSuffix(w, "s")] = true
		}
		return found
	}
	name, description := tokens(c.Name), tokens(c.instructions)
	hits, detail := 0, 0
	for word := range tokens(text) {
		if name[word] {
			hits++
		} else if description[word] {
			detail++
		}
	}
	if hits >= 2 {
		return 85 + min(hits, 5)
	}
	if hits == 1 && (detail > 0 || len(name) == 1) {
		return 60 + min(detail, 5)
	}
	if detail >= 3 && c.Flow == "" {
		return 50 + min(detail, 5)
	}
	return 0
}

var (
	phraseSQL        = routePhrase(`sql|s q l|postgresql|postgres|mysql|database queries|query optimi[sz]ation|inner join|left join|window functions?`)
	resumeIntent     = routePhrase(`resume|curriculum vitae|cv|cover letter|ats score`)
	designIntent     = routePhrase(`system design|distributed systems?|load balanc(?:er|ing)|microservices|design a scalable|system architecture`)
	docsIntent       = routePhrase(`documentation|readme|api reference|technical documentation`)
	ignoredRouteWord = func() map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.Fields("that this with from some then what where when which will could would about please have like more your help need want tell give show write make first last only answer describe provide explain details explain examples example questions question time approach include compare useful step steps plan ready prepare create review expert coach personal mentor reviewer assistant agent senior writer planner preparation practice project guide learning support using simple short") {
			m[w] = true
		}
		return m
	}()
)

func chooseAssistant(text string, catalog []assistantCandidate) (assistantCandidate, bool) {
	if noAutomatic.MatchString(text) {
		return assistantCandidate{}, false
	}
	best, runner := 0, 0
	var selected assistantCandidate
	for _, c := range catalog {
		score := specialistScore(c, text)
		if score > best {
			runner = best
			best = score
			selected = c
		} else if score > runner {
			runner = score
		}
	}
	return selected, best > 0 && best-runner < 3
}

func (a *authAPI) automaticAgent(w http.ResponseWriter, r *http.Request, p principal, in voiceAgentInput, cmd string) {
	general := func() { respond(w, 200, map[string]string{"status": "general"}) }
	text := normalizedRequest(cmd)
	if text == "" || noAutomatic.MatchString(text) {
		general()
		return
	}
	if validWorkflowID(in.Previous) && (followIntent.MatchString(text) || referBack.MatchString(text)) {
		a.voiceContinuation(w, r, p, in, cmd)
		return
	}
	rows, err := a.store.Query(r.Context(), `SELECT id::text,name,'' AS flow,instructions,'','','' FROM agents
 WHERE user_id=$1 AND archived_at IS NULL
 UNION ALL
 SELECT l.id::text,f.name,f.id::text,'',l.name,a.name,b.name FROM review_workflows f
 JOIN agents l ON l.id=f.lead JOIN agents a ON a.id=f.author JOIN agents b ON b.id=f.reviewer
 WHERE l.user_id=$1 AND a.user_id=$1 AND b.user_id=$1 AND l.max_iterations>=3
 AND l.archived_at IS NULL AND a.archived_at IS NULL AND b.archived_at IS NULL LIMIT 201`, p.owner)
	if err != nil {
		reject(w, 503)
		return
	}
	catalog := []assistantCandidate{}
	for rows.Next() {
		var c assistantCandidate
		if rows.Scan(&c.Agent, &c.Name, &c.Flow, &c.instructions, &c.roles[0], &c.roles[1], &c.roles[2]) != nil {
			rows.Close()
			reject(w, 503)
			return
		}
		catalog = append(catalog, c)
	}
	rows.Close()
	if rows.Err() != nil {
		reject(w, 503)
		return
	}
	if len(catalog) > 200 {
		general()
		return
	}
	selected, ambiguous := chooseAssistant(text, catalog)
	if ambiguous {
		voiceAnswer(w, "More than one specialist matches. Please say ask followed by the agent name and your question, or name a workflow.")
		return
	}
	if selected.Agent == "" {
		general()
		return
	}
	var agent pgtype.UUID
	agent.Scan(selected.Agent)
	a.queueChat(w, r, p, agent, chatSubmission{Task: cmd, Thread: in.RequestID, WorkflowID: selected.Flow, routeLabel: selected.Name}, []string{in.RequestID}, true)
}
