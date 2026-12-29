package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Only the fixed local worker entry point receives the command, via stdin.
// Do not inherit credentials. Only an opted-in chat can receive the provider key.
func inference(ctx context.Context, text string, conversation bool, key string, first func(string) error) ([]byte, error) {
	dir, err := filepath.Abs("../worker")
	if err != nil {
		return nil, err
	}
	module := "gateway.planner"
	if conversation {
		module = "gateway.conversation"
	}
	cmd := exec.CommandContext(ctx, filepath.Join(dir, ".venv", "Scripts", "python.exe"), "-E", "-s", "-m", module)
	cmd.Dir = dir
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir()}
	if conversation && key != "" {
		cmd.Env = append(cmd.Env, "GROQ_API_KEY="+key)
	}
	cmd.Stdin = strings.NewReader(text)
	cmd.WaitDelay = time.Second
	if conversation && first != nil {
		cmd.Args = append(cmd.Args, "--stream")
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err = cmd.Start(); err != nil {
			return nil, err
		}
		result, err := readSpeech(bufio.NewScanner(pipe), first)
		if err != nil {
			_ = cmd.Process.Kill()
		}
		waitErr := cmd.Wait()
		return result, errors.Join(err, waitErr)
	}
	return cmd.Output()
}

func readSpeech(lines *bufio.Scanner, first func(string) error) ([]byte, error) {
	var result []byte
	var prefix string
	count := 0
	for lines.Scan() {
		var frame struct {
			First  string
			Answer string
		}
		if result != nil || json.Unmarshal(lines.Bytes(), &frame) != nil {
			return nil, errors.New("invalid speech event")
		}
		if frame.First != "" {
			count++
			if count > 64 || len(frame.First) <= len(prefix) || !strings.HasPrefix(frame.First, prefix) || !validSpeech(frame.First) || frame.Answer != "" {
				return nil, errors.New("invalid speech prefix")
			}
			prefix = frame.First
			if err := first(prefix); err != nil {
				return nil, err
			}
		} else {
			if !strings.HasPrefix(frame.Answer, prefix) {
				return nil, errors.New("speech prefix mismatch")
			}
			result = bytes.Clone(lines.Bytes())
		}
	}
	return result, lines.Err()
}

func localProposal(ctx context.Context, text string) ([]string, error) {
	data, err := inference(ctx, text, false, "", nil)
	if err != nil {
		return nil, err
	}
	var commands []string
	err = json.Unmarshal(bytes.TrimSpace(data), &commands)
	return commands, err
}

type speechTurn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}
type conversationInput struct {
	Memory   bool         `json:"memory,omitempty"`
	Auto     bool         `json:"auto"`
	Question string       `json:"question"`
	History  []speechTurn `json:"history"`
}

func validSpeech(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 1000 && !strings.ContainsRune(s, 0)
}
func (a *authAPI) desktopChat(w http.ResponseWriter, r *http.Request, p principal) {
	var in conversationInput
	if !decodeBounded(w, r, &in, 32768) {
		return
	}
	if !validSpeech(in.Question) || len(in.History) > 3 || (in.Memory && (in.Auto || len(in.History) > 0)) {
		reject(w, 400)
		return
	}
	for _, turn := range in.History {
		if !validSpeech(turn.Question) || !validSpeech(turn.Answer) {
			reject(w, 400)
			return
		}
	}
	if !a.desktop.planning.TryLock() {
		reject(w, 429)
		return
	}
	defer a.desktop.planning.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	var saved personalMemory
	if in.Memory {
		var err error
		saved, err = a.loadMemory(ctx, p)
		if err != nil {
			reject(w, 503)
			return
		}
		in.History = saved.contextFor(in.Question)
	}
	data, _ := json.Marshal(struct {
		conversationInput
		Profile []string `json:"profile,omitempty"`
	}{in, saved.Profile})
	key := ""
	if in.Auto {
		key = a.desktop.groqKey
	}
	var first func(string) error
	started := false
	mode := r.URL.Query().Get("stream")
	if mode == "1" || mode == "2" {
		first = func(sentence string) error {
			if started && mode == "1" {
				return nil
			}
			if !started {
				started = true
				w.Header().Set("Content-Type", "application/x-ndjson")
				w.Header().Set("Cache-Control", "no-store")
			}
			field := "first"
			if mode == "2" {
				field = "prefix"
			}
			if err := json.NewEncoder(w).Encode(map[string]string{field: sentence}); err != nil {
				return err
			}
			return http.NewResponseController(w).Flush()
		}
	}
	fail := func() {
		if started {
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "incomplete"})
			return
		}
		reject(w, 503)
	}
	out, err := inference(ctx, string(data), true, key, first)
	var reply struct {
		Answer   string `json:"answer"`
		Provider string `json:"provider"`
		Reason   string `json:"reason"`
	}
	if err != nil || ctx.Err() != nil || json.Unmarshal(out, &reply) != nil || !validSpeech(reply.Answer) || !(reply.Provider == "Qwen" || (key != "" && reply.Provider == "Groq")) {
		fail()
		return
	}
	if in.Auto && key == "" {
		reply.Reason = "no Groq key"
	}
	if in.Memory {
		saved.add(speechTurn{Question: in.Question, Answer: reply.Answer})
		if err := a.saveMemory(ctx, p, saved); err != nil {
			fail()
			return
		}
		reply.Reason = "local memory"
	}
	if started {
		_ = json.NewEncoder(w).Encode(reply)
		return
	}
	respond(w, 200, reply)
}

func validateProposal(commands []string) ([]desktopStep, bool) {
	if len(commands) < 1 || len(commands) > 5 {
		return nil, false
	}
	steps := make([]desktopStep, 0, len(commands))
	for _, command := range commands {
		if separator.MatchString(command) {
			return nil, false
		}
		step, ok := parseStep(strings.TrimSpace(command))
		if !ok || step.Operation == "vision" || step.Operation == "screen" || step.Operation == "media" || step.Operation == "calculate" || step.Operation == "task" || step.Operation == "system" || step.Operation == "music" {
			return nil, false
		}
		steps = append(steps, step)
	}
	return steps, true
}

func (a *authAPI) desktopPlan(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		Command string `json:"command"`
	}
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Command) == "" || utf8.RuneCountInString(in.Command) > 1000 {
		reject(w, 400)
		return
	}
	g := a.desktop
	if steps, ok := parsePlan(in.Command); ok && len(steps) == 1 && (steps[0].Pick > 0 || steps[0].Operation == "media" || steps[0].Operation == "calculate") {
		respond(w, 200, map[string]any{"steps": steps, "ticket": g.reserve(p.sessionHash, steps)})
		return
	}
	if !g.planning.TryLock() {
		reject(w, 429)
		return
	}
	defer g.planning.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	commands, err := g.propose(ctx, in.Command)
	if err != nil || ctx.Err() != nil {
		reject(w, 503)
		return
	}
	steps, ok := validateProposal(commands)
	if !ok {
		reject(w, 422)
		return
	}
	applyBrowserChoice(steps, in.Command)
	respond(w, 200, map[string]any{"steps": steps, "ticket": g.reserve(p.sessionHash, steps)})
}

func applyBrowserChoice(steps []desktopStep, command string) {
	// A model-generated browser name never authorizes a Chrome override.
	source := separator.Split(strings.TrimSpace(command), 6)
	for i := range steps {
		if steps[i].URL == "" {
			continue
		}
		raw := ""
		if len(source) == 1 {
			raw = source[0]
		} else if i < len(source) {
			raw = source[i]
		}
		browser, _ := browserChoice(greeting.ReplaceAllString(raw, ""))
		steps[i].App = "Brave"
		if browser == "chrome" {
			steps[i].App = "Chrome"
		}
		if strings.HasSuffix(steps[i].URL, "://newtab/") {
			steps[i].URL = browser + "://newtab/"
		}
	}
}
