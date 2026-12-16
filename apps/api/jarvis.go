package main

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Only the local operator can propose or confirm these actions. Never expose
// this capability to model tools, queued jobs, API keys or container deployments.
type desktopAction struct {
	App string `json:"app"`
	URL string `json:"url,omitempty"`
}

var channelHandle = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.-]{1,29}$")
var videoID = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")
var channelSearch = regexp.MustCompile("(?i)^search (?:youtube )?channel @?([a-z0-9_][a-z0-9_.-]{1,29}) for (.+)$")
var siteSearch = regexp.MustCompile("(?i)^search (?:for )?(.+) on (google|youtube)$")

func watchID(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	var id string
	switch u.Host {
	case "youtu.be":
		id = strings.TrimPrefix(u.Path, "/")
	case "youtube.com", "www.youtube.com", "m.youtube.com":
		if u.Path == "/watch" {
			id = u.Query().Get("v")
		} else if strings.HasPrefix(u.Path, "/shorts/") {
			id = strings.TrimPrefix(u.Path, "/shorts/")
		}
	}
	if videoID.MatchString(id) {
		return id
	}
	return ""
}

func parseDesktop(raw string) (desktopAction, bool) {
	var none desktopAction
	if utf8.RuneCountInString(raw) > 240 || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return none, false
	}
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	lower := strings.ToLower(s)
	for _, prefix := range []string{"hey jarvis, ", "hey jarvis ", "please "} {
		if strings.HasPrefix(lower, prefix) {
			s = strings.TrimSpace(s[len(prefix):])
			lower = strings.ToLower(s)
		}
	}
	web := func(dest string) (desktopAction, bool) { return desktopAction{"Chrome", dest}, true }
	switch lower {
	case "open calculator", "launch calculator":
		return desktopAction{App: "Calculator"}, true
	case "open notepad", "launch notepad":
		return desktopAction{App: "Notepad"}, true
	case "open chrome", "open google chrome", "launch chrome", "open browser":
		return web("chrome://newtab/")
	case "open google":
		return web("https://www.google.com/")
	case "open youtube", "open you tube":
		return web("https://www.youtube.com/")
	}
	for _, prefix := range []string{"open youtube channel ", "open channel "} {
		if strings.HasPrefix(lower, prefix) {
			handle := strings.TrimPrefix(strings.TrimSpace(s[len(prefix):]), "@")
			if !channelHandle.MatchString(handle) {
				return none, false
			}
			return web("https://www.youtube.com/@" + handle + "/videos")
		}
	}
	if parts := channelSearch.FindStringSubmatch(s); parts != nil {
		return web("https://www.youtube.com/@" + parts[1] + "/search?query=" + url.QueryEscape(parts[2]))
	}
	for _, prefix := range []string{"play youtube video ", "play video ", "play ", "open ", ""} {
		if strings.HasPrefix(lower, prefix) {
			arg := strings.TrimSpace(s[len(prefix):])
			if strings.HasSuffix(prefix, "video ") && videoID.MatchString(arg) {
				return web("https://www.youtube.com/watch?v=" + arg)
			}
			if id := watchID(arg); id != "" {
				return web("https://www.youtube.com/watch?v=" + id)
			}
		}
	}
	if parts := siteSearch.FindStringSubmatch(s); parts != nil {
		s = "search " + strings.ToLower(parts[2]) + " for " + parts[1]
		lower = strings.ToLower(s)
	}
	for _, prefix := range []string{"open youtube and search for ", "open youtube and search ", "open chrome and search for ", "search youtube for ", "search youtube ", "search google for ", "google ", "search for "} {
		if !strings.HasPrefix(lower, prefix) {
			continue
		}
		q := strings.TrimSpace(s[len(prefix):])
		if q == "" || strings.EqualFold(q, "for") {
			return none, false
		}
		if strings.Contains(prefix, "youtube") {
			return web("https://www.youtube.com/results?search_query=" + url.QueryEscape(q))
		}
		return web("https://www.google.com/search?q=" + url.QueryEscape(q))
	}
	return none, false
}

func launchDesktop(action desktopAction) error {
	var cmd *exec.Cmd
	switch action.App {
	case "Calculator":
		cmd = exec.Command(`C:\Windows\System32\calc.exe`)
	case "Notepad":
		cmd = exec.Command(`C:\Windows\System32\notepad.exe`)
	case "Chrome":
		cmd = exec.Command(`C:\Program Files\Google\Chrome\Application\chrome.exe`, action.URL)
	default:
		return os.ErrInvalid
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

type desktopGate struct {
	mu            sync.Mutex
	session       []byte
	ticket        string
	steps         []desktopStep
	home          string
	running       sync.Mutex
	planning      sync.Mutex
	propose       func(context.Context, string) ([]string, error)
	expires, last time.Time
	launch        func(desktopAction) error
}

func nativeDesktop() *desktopGate {
	if runtime.GOOS != "windows" || os.Getenv("AGENTOS_JARVIS") != "1" || os.Getenv("AGENTOS_CONTAINER") == "1" || os.Getenv("AGENTOS_RESTRICTED") == "1" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return &desktopGate{launch: launchDesktop, home: home, propose: localProposal}
}

func (g *desktopGate) reserve(session []byte, steps []desktopStep) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.session = session
	g.ticket = secret("preview_")
	g.steps = steps
	g.expires = time.Now().Add(time.Minute)
	return g.ticket
}

func (g *desktopGate) take(session []byte, ticket string) ([]desktopStep, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	if ticket == "" || ticket != g.ticket || !bytes.Equal(session, g.session) || !now.Before(g.expires) {
		return nil, 409
	}
	steps := g.steps
	g.ticket, g.session, g.steps = "", nil, nil
	if now.Sub(g.last) < 2*time.Second {
		return nil, 429
	}
	g.last = now
	return steps, 200
}

func (a *authAPI) desktopPreview(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		Command string `json:"command"`
		Plan    bool   `json:"plan"`
	}
	if !decode(w, r, &in) {
		return
	}
	steps, ok := parsePlan(in.Command)
	if !ok || (!in.Plan && (len(steps) != 1 || steps[0].Operation != "")) {
		reject(w, 400)
		return
	}
	response := map[string]any{"steps": steps, "ticket": a.desktop.reserve(p.sessionHash, steps)}
	if len(steps) == 1 && steps[0].Operation == "" {
		response["action"] = steps[0].desktopAction
	}
	respond(w, 200, response)
}

func (a *authAPI) desktopConfirm(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		Ticket string `json:"ticket"`
	}
	if !decode(w, r, &in) {
		return
	}
	steps, status := a.desktop.take(p.sessionHash, in.Ticket)
	if status != 200 {
		reject(w, status)
		return
	}
	if !a.desktop.running.TryLock() {
		reject(w, 429)
		return
	}
	defer a.desktop.running.Unlock()
	id := secret("plan_")
	audit := func(ctx context.Context, kind string, index int) error {
		step := steps[index]
		return auditSecurity(ctx, a.q, p, kind, map[string]any{"app": step.App, "operation": step.Operation, "id": id, "step": index + 1, "total": len(steps)})
	}
	reports := a.desktop.execute(r.Context(), steps, audit)
	statusText := "completed"
	if reports[len(reports)-1].Status != "completed" {
		statusText = "stopped"
		if len(steps) == 1 && steps[0].Operation == "" {
			if reports[0].Status == "failed" {
				reject(w, 502)
			} else {
				reject(w, 503)
			}
			return
		}
	} else if len(steps) == 1 && steps[0].Operation == "" {
		statusText = "started"
	}
	respond(w, 200, map[string]any{"status": statusText, "results": reports})
}

func (g *desktopGate) execute(ctx context.Context, steps []desktopStep, audit func(context.Context, string, int) error) []stepReport {
	reports := make([]stepReport, 0, len(steps))
	for i, step := range steps {
		if ctx.Err() != nil || audit(ctx, "desktop.approved", i) != nil || ctx.Err() != nil {
			return append(reports, stepReport{"blocked", "Stopped before execution. Check the audit service."})
		}
		var err error
		kind := "desktop.completed"
		report := stepReport{Status: "completed"}
		if step.Operation == "" {
			err = g.launch(step.desktopAction)
			kind = "desktop.started"
			report.Output = "Launch request sent to " + step.App + ". Check the window to verify the result."
		} else {
			report.Output, err = fileStep(g.home, step)
		}
		if err != nil {
			kind = "desktop.failed"
			report = stepReport{"failed", failureReason(err)}
		}
		final, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		auditErr := audit(final, kind, i)
		cancel()
		if auditErr != nil {
			return append(reports, stepReport{"uncertain", "Outcome could not be recorded. Check the workspace before retrying."})
		}
		reports = append(reports, report)
		if err != nil {
			break
		}
	}
	return reports
}
