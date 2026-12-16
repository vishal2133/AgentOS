package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Only the fixed local worker entry point receives the command, via stdin.
// Do not inherit API credentials, Groq keys or Python environment overrides.
func localProposal(ctx context.Context, text string) ([]string, error) {
	dir, err := filepath.Abs("../worker")
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(dir, ".venv", "Scripts", "python.exe"), "-E", "-s", "-m", "gateway.planner")
	cmd.Dir = dir
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir()}
	cmd.Stdin = strings.NewReader(text)
	cmd.WaitDelay = time.Second
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var commands []string
	err = json.Unmarshal(bytes.TrimSpace(data), &commands)
	return commands, err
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
		if !ok {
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
	respond(w, 200, map[string]any{"steps": steps, "ticket": g.reserve(p.sessionHash, steps)})
}
