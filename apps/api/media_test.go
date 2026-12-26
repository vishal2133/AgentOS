package main

import (
	"context"
	"errors"
	"testing"
)

func TestMediaCommands(t *testing.T) {
	for cmd, want := range map[string]string{
		"Hey Jarvis, pause the video.": "pause", "Can you resume YouTube?": "resume", "Skip this video": "next", "Play the next video": "next",
		"previous video": "previous", "mute": "mute", "unmute the volume": "unmute", "turn the volume up": "louder",
		"decrease the volume": "quieter", "set volume to 30%": "volume 30", "set the volume to 100 percent": "volume 100",
		"rewind 10 seconds": "back", "skip forward 10 seconds": "forward",
	} {
		step, ok := parseStep(cmd)
		if !ok || step.Operation != "media" || step.Control != want {
			t.Errorf("%s: %#v", cmd, step)
		}
	}
	for _, s := range []string{"volume 101", "volume -2", "pause; launch", "mute microphone", "skip ads", "volume 50 && calc"} {
		if _, ok := mediaStep(s); ok {
			t.Error(s)
		}
	}
	if _, ok := validateProposal([]string{"mute"}); ok {
		t.Fatal("AI-generated control")
	}
}

func TestMediaApproval(t *testing.T) {
	calls := 0
	gate := desktopGate{media: func(_ context.Context, control string) (string, error) {
		calls++
		if control != "pause" {
			t.Fatal(control)
		}
		return "ok", nil
	}}
	steps, _ := parsePlan("pause the video")
	deny := func(context.Context, string, int) error { return errors.New("audit unavailable") }
	allow := func(context.Context, string, int) error { return nil }
	if gate.execute(t.Context(), steps, deny)[0].Status != "blocked" || calls != 0 {
		t.Fatal("unapproved")
	}
	if gate.execute(t.Context(), steps, allow)[0].Status != "completed" || calls != 1 {
		t.Fatal("not applied once")
	}
}
