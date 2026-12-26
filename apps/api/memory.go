package main

import (
	"context"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type personalMemory struct {
	History []speechTurn `json:"history"`
	Profile []string     `json:"profile"`
}

func (a *authAPI) loadMemory(ctx context.Context, p principal) (personalMemory, error) {
	var m personalMemory
	err := a.store.QueryRow(ctx, `SELECT COALESCE(turns,'[]'::jsonb),COALESCE(profile,'[]'::jsonb)
 FROM (VALUES(1)) AS dummy(n) LEFT JOIN jarvis_memory ON user_id=$1`, p.owner).Scan(&m.History, &m.Profile)
	return m, err
}

func (a *authAPI) saveMemory(ctx context.Context, p principal, m personalMemory) error {
	_, err := a.store.Exec(ctx, `INSERT INTO jarvis_memory(user_id,turns,profile) VALUES ($1,$2,$3)
 ON CONFLICT(user_id) DO UPDATE SET turns=EXCLUDED.turns,profile=EXCLUDED.profile`, p.owner, m.History, m.Profile)
	return err
}

var remember = regexp.MustCompile(`(?i)^(?:please )?remember(?: that)?[,:]? +`)
var personal = regexp.MustCompile(`(?i)^(my [\pL0-9 '’-]{1,48}? is |call me |i prefer |i like |i am learning |i'm learning |i work as )(.+)$`)
var sensitive = regexp.MustCompile(`(?i)password|secret|api[ _-]?key|access token|passcode|gsk_|aos_[sk]_`)

func factKey(s string) string {
	if match := personal.FindStringSubmatch(s); match != nil {
		key := strings.ReplaceAll(strings.ToLower(match[1]), "favourite", "favorite")
		if key == "call me " {
			return "my name is "
		}
		if key != "i like " {
			return key
		}
	}
	return strings.ToLower(s)
}

func (m *personalMemory) add(t speechTurn) {
	m.History = append(m.History, t)
	if len(m.History) > 100 {
		m.History = m.History[len(m.History)-100:]
	}
	q := strings.TrimSpace(t.Question)
	fact := strings.TrimSpace(remember.ReplaceAllString(q, ""))
	if fact == "" || len([]rune(fact)) > 180 || strings.HasSuffix(fact, "?") || sensitive.MatchString(fact) || (fact == q && !personal.MatchString(fact)) {
		return
	}
	kept := m.Profile[:0]
	for _, old := range m.Profile {
		if factKey(old) != factKey(fact) {
			kept = append(kept, old)
		}
	}
	m.Profile = append(kept, fact)
	if len(m.Profile) > 16 {
		m.Profile = m.Profile[len(m.Profile)-16:]
	}
}

func keywords(text string) map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(word) > 2 && !strings.Contains(" the and was how what when why are you did that this tell about remember please have from your with for can could would ", " "+word+" ") {
			words[word] = true
		}
	}
	return words
}

// Keep two recent turns and retrieve the two best earlier matches, newest first on ties.
func (m personalMemory) contextFor(question string) []speechTurn {
	n := len(m.History)
	if n <= 3 {
		return m.History
	}
	terms := keywords(question)
	type match struct{ idx, score int }
	var matches []match
	for i := n - 3; i >= 0; i-- {
		t := m.History[i]
		score := 0
		for word := range keywords(t.Question + " " + t.Answer) {
			if terms[word] {
				score++
			}
		}
		if score > 0 {
			matches = append(matches, match{i, score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	if len(matches) > 2 {
		matches = matches[:2]
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].idx < matches[j].idx })
	var result []speechTurn
	for _, hit := range matches {
		result = append(result, m.History[hit.idx])
	}
	return append(result, m.History[n-2:]...)
}

func (a *authAPI) desktopMemory(w http.ResponseWriter, r *http.Request, p principal) {
	if r.Method == http.MethodDelete {
		// Serialize deletion with chat so an in-flight answer cannot restore cleared history.
		if !a.desktop.planning.TryLock() {
			reject(w, 429)
			return
		}
		defer a.desktop.planning.Unlock()
		if _, err := a.store.Exec(r.Context(), "DELETE FROM jarvis_memory WHERE user_id=$1", p.owner); err != nil {
			reject(w, 503)
			return
		}
		respond(w, 200, map[string]string{"status": "cleared"})
		return
	}
	history, err := a.loadMemory(r.Context(), p)
	if err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, history)
}
