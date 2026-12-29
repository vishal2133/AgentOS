package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var visionUnavailable = errors.New("local screen analysis unavailable")
var readScreen = regexp.MustCompile("(?i)^(?:read|read out|read aloud|scan) (?:all (?:the )?(?:text|words) (?:on|from) |(?:the )?text (?:on|from) |everything on )?(?:my |the |this )?(?:entire |full |whole )?screen(?: aloud| to me)?$")
var askScreen = regexp.MustCompile("(?i)^(?:(?:look at|analy[sz]e|describe|explain|summari[sz]e|check|inspect|understand) (?:my |the |this )?(?:entire |full |whole )?screen\\b.*|(?:what|where|which|why|how|can|is|do|tell me|help me|find|explain|summari[sz]e|analy[sz]e|describe|debug|review|check)\\b.*\\b(?:on|in|at|from) (?:my |the |this )?(?:entire |whole |full )?screen\\b.*)$")

func visionStep(raw string) (desktopStep, bool) {
	q := strings.TrimSpace(spokenRequest.ReplaceAllString(strings.TrimRight(raw, ".?!"), ""))
	if !validSpeech(q) || utf8.RuneCountInString(q) > 240 {
		return desktopStep{}, false
	}
	c := "analyze"
	if readScreen.MatchString(q) {
		c = "read"
	} else if !askScreen.MatchString(q) {
		return desktopStep{}, false
	}
	return desktopStep{Operation: "vision", Control: c, Text: q, desktopAction: desktopAction{App: "Windows"}}, true
}

type visionPayload struct {
	Text     string `json:"text"`
	Image    string `json:"image"`
	Question string `json:"question"`
}

func captureScreen(ctx context.Context, mode string) (visionPayload, error) {
	var shot visionPayload
	if mode != "read" && mode != "analyze" && mode != "fixture" {
		return shot, visionUnavailable
	}
	script, err := filepath.Abs("../windows/vision.ps1")
	if err != nil {
		return shot, visionUnavailable
	}
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-File", script, mode)
	cmd.Env = desktopEnvironment()
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil || len(out) > 3200000 || json.Unmarshal(out, &shot) != nil {
		return visionPayload{}, visionUnavailable
	}
	return shot, nil
}

func analyzeScreen(ctx context.Context, shot visionPayload) (string, error) {
	dir, err := filepath.Abs("../worker")
	if err != nil {
		return "", visionUnavailable
	}
	body, err := json.Marshal(shot)
	if err != nil {
		return "", visionUnavailable
	}
	cmd := exec.CommandContext(ctx, filepath.Join(dir, ".venv", "Scripts", "python.exe"), "-E", "-s", "-m", "gateway.vision")
	cmd.Dir = dir
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir()}
	cmd.WaitDelay = time.Second
	cmd.Stdin = strings.NewReader(string(body))
	out, err := cmd.Output()
	var reply struct{ Answer string }
	if err != nil || json.Unmarshal(out, &reply) != nil || !validSpeech(reply.Answer) {
		return "", visionUnavailable
	}
	return reply.Answer, nil
}

func inspectScreen(ctx context.Context, step desktopStep) (string, error) {
	expected, ok := visionStep(step.Text)
	if !ok || expected.Control != step.Control || step.App != "Windows" || step.Operation != "vision" {
		return "", visionUnavailable
	}
	bounded, cancel := context.WithTimeout(ctx, 56*time.Second)
	defer cancel()
	shot, err := captureScreen(bounded, step.Control)
	if err != nil {
		return "", err
	}
	if step.Control == "read" {
		if strings.TrimSpace(shot.Text) == "" {
			return "I could not detect readable text on the screen.", nil
		}
		return shot.Text, nil
	}
	shot.Question = step.Text
	return analyzeScreen(bounded, shot)
}
