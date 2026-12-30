package main

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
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
var browserSuffix = regexp.MustCompile(`(?i)\s+(?:in|from|on|with|using|via)\s+(?:google )?(chrome|brave)(?: browser)?$`)
var browserPrefix = regexp.MustCompile(`(?i)^(?:use|using|in|from|on|open|launch) (?:google )?(chrome|brave)(?: browser)?(?:,? (?:and |to )?)`)

func browserChoice(s string) (string, string) {
	s = strings.TrimSpace(strings.TrimRight(s, ".!"))
	if m := browserSuffix.FindStringSubmatch(s); m != nil {
		return strings.ToLower(m[1]), s[:len(s)-len(m[0])]
	}
	if m := browserPrefix.FindStringSubmatch(s); m != nil {
		return strings.ToLower(m[1]), s[len(m[0]):]
	}
	switch strings.ToLower(s) {
	case "open chrome", "open google chrome", "launch chrome", "open chrome browser":
		return "chrome", "open browser"
	}
	return "brave", s
}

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
	browser, s := browserChoice(s)
	lower = strings.ToLower(s)
	web := func(dest string) (desktopAction, bool) {
		if browser == "chrome" {
			return desktopAction{"Chrome", dest}, true
		}
		return desktopAction{"Brave", dest}, true
	}
	switch lower {
	case "open vs code", "open vscode", "open visual studio code":
		return desktopAction{App: "VS Code"}, true
	case "open agentos", "open agent os", "open agentos dashboard", "open agent os dashboard", "open the agentos dashboard", "open the agent os dashboard":
		return web("http://127.0.0.1:5173/")
	case "open agentos in vs code", "open agent os in vs code", "open agentos in vscode", "open agent os in vscode", "open my project":
		return desktopAction{App: "AgentOS in VS Code"}, true
	case "open downloads", "open my downloads", "open downloads folder", "open my downloads folder":
		return desktopAction{App: "Downloads"}, true
	case "open calculator", "launch calculator":
		return desktopAction{App: "Calculator"}, true
	case "open notepad", "launch notepad":
		return desktopAction{App: "Notepad"}, true
	case "open browser", "open brave", "open brave browser", "launch brave":
		return web(browser + "://newtab/")
	case "open google":
		return web("https://www.google.com/")
	case "open youtube", "open you tube", "youtube":
		return web("https://www.youtube.com/")
	}
	if destination := dailyDestination(s); destination != "" {
		return web(destination)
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

const bravePath = `C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`
const chromePath = `C:\Program Files\Google\Chrome\Application\chrome.exe`

func launchDesktop(action desktopAction) error {
	var cmd *exec.Cmd
	switch action.App {
	case "VS Code", "AgentOS in VS Code":
		exe := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Microsoft VS Code", "Code.exe")
		if !filepath.IsAbs(exe) {
			return os.ErrInvalid
		}
		if _, err := os.Stat(exe); err != nil {
			exe = `C:\Program Files\Microsoft VS Code\Code.exe`
		}
		args := []string{}
		if action.App == "AgentOS in VS Code" {
			root, err := filepath.Abs("../..")
			if err != nil {
				return err
			}
			if _, err = os.Stat(filepath.Join(root, "apps", "api", "go.mod")); err != nil {
				return err
			}
			args = append(args, root)
		}
		cmd = exec.Command(exe, args...)
	case "Downloads":
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		folder := filepath.Join(home, "Downloads")
		if _, err = os.Stat(folder); err != nil {
			return err
		}
		cmd = exec.Command(`C:\Windows\explorer.exe`, folder)
	case "Calculator":
		cmd = exec.Command(`C:\Windows\System32\calc.exe`)
	case "Notepad":
		cmd = exec.Command(`C:\Windows\System32\notepad.exe`)
	case "Chrome":
		cmd = exec.Command(chromePath, action.URL)
	case "Brave":
		cmd = exec.Command(bravePath, action.URL)
	default:
		return os.ErrInvalid
	}
	cmd.Env = desktopEnvironment()
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

type desktopGate struct {
	page          pageContext // serialized by running, never persisted or audited
	groqKey       string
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
	resolve       func(context.Context, desktopStep) (string, error)
	media         func(context.Context, string) (string, error)
}

func nativeDesktop() *desktopGate {
	if runtime.GOOS != "windows" || os.Getenv("AGENTOS_JARVIS") != "1" || os.Getenv("AGENTOS_CONTAINER") == "1" || os.Getenv("AGENTOS_RESTRICTED") == "1" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return &desktopGate{launch: launchDesktop, resolve: resolveVideo, media: controlMedia, home: home, propose: localProposal, groqKey: os.Getenv("GROQ_API_KEY")}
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
	if intent, message, matched := parseEvent(in.Command, time.Now()); in.Plan && matched {
		var step desktopStep
		if message == "" {
			step, message = prepareEvent(r.Context(), intent)
		}
		if message != "" {
			respond(w, 200, map[string]string{"answer": message})
			return
		}
		steps := []desktopStep{step}
		respond(w, 200, map[string]any{"steps": steps, "ticket": a.desktop.reserve(p.sessionHash, steps)})
		return
	}
	steps, ok := parsePlan(in.Command)
	if !ok {
		action, matched, err := a.agentShortcut(r.Context(), p, in.Command)
		if err != nil {
			reject(w, 503)
			return
		}
		if matched {
			steps = []desktopStep{{desktopAction: action}}
			ok = true
		}
	}
	if !ok || (!in.Plan && (len(steps) != 1 || steps[0].Operation != "" || steps[0].Pick != 0)) {
		reject(w, 400)
		return
	}
	response := map[string]any{"steps": steps, "ticket": a.desktop.reserve(p.sessionHash, steps)}
	if _, batch := launchList(in.Command); batch {
		response["batch"] = true
	}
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
		return auditSecurity(ctx, a.q, p, kind, map[string]any{"app": step.App, "operation": step.Operation, "control": step.Control, "id": id, "step": index + 1, "total": len(steps)})
	}
	a.desktop.page.bind(p.sessionHash, time.Now())
	reports := a.desktop.executePlan(r.Context(), steps, audit, func(ctx context.Context, s desktopStep) (string, error) { return a.personalTask(ctx, p, s) })
	statusText := "completed"
	if reports[len(reports)-1].Status != "completed" {
		statusText = "stopped"
		if len(steps) == 1 && steps[0].Operation == "" && steps[0].Pick == 0 {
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
	return g.executePlan(ctx, steps, audit, nil)
}
func (g *desktopGate) executePlan(ctx context.Context, steps []desktopStep, audit func(context.Context, string, int) error, task func(context.Context, desktopStep) (string, error)) []stepReport {
	reports := make([]stepReport, 0, len(steps))
	for i, step := range steps {
		if ctx.Err() != nil || audit(ctx, "desktop.approved", i) != nil || ctx.Err() != nil {
			return append(reports, stepReport{"blocked", "Stopped before execution. Check the audit service."})
		}
		var err error
		kind := "desktop.completed"
		report := stepReport{Status: "completed"}
		if step.Operation == "" {
			if step.Pick > 0 {
				id, lookupErr := g.resolve(ctx, step)
				if lookupErr != nil || !videoID.MatchString(id) || ctx.Err() != nil {
					err = videoUnavailable
				} else {
					step.URL = "https://www.youtube.com/watch?v=" + id
				}
			}
			if err == nil {
				err = g.launch(step.desktopAction)
			}
			kind = "desktop.started"
			report.Output = "Launch request sent to " + step.App + ". Check the window to verify the result."
			if step.Pick > 0 {
				report.Output += " " + step.URL
			}
		} else if step.Operation == "calendar" && step.edit != nil && len(steps) == 1 {
			timed, stop := context.WithTimeout(ctx, 12*time.Second)
			err = step.edit.Apply(timed)
			stop()
			report.Output = map[string]string{"create": "Event created on Google Calendar.", "move": "Event rescheduled on Google Calendar.", "cancel": "Event cancelled on Google Calendar."}[step.Control]
		} else if step.Operation == "music" {
			report.Output, err = g.playMusic(ctx, step)
		} else if step.Operation == "task" && task != nil {
			report.Output, err = task(ctx, step)
		} else if step.Operation == "calculate" {
			if step.App == "Calculator" {
				err = g.launch(step.desktopAction)
			}
			report.Output = step.Text
		} else if step.Operation == "vision" {
			report.Output, err = inspectScreen(ctx, step)
		} else if step.Operation == "screen" {
			report.Output, err = g.page.execute(ctx, step)
		} else if step.Operation == "media" || step.Operation == "system" {
			if g.media == nil {
				err = mediaUnavailable
			} else {
				report.Output, err = g.media(ctx, step.Control)
			}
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
