package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestBriefingSwitch(t *testing.T) {
	for _, s := range []string{"Good morning!", "Good afternoon", "Good evening."} {
		step, ok := parseStep(s)
		if !ok || step.Control != "briefing" {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"Good night", "List tasks", "Give me my daily briefing", "Let's start working", "Open my calendar"} {
		if step, _ := parseStep(s); step.Control == "briefing" {
			t.Fatal(s)
		}
	}
	cfg := briefingConfig{Current: city{Name: "first"}, Next: city{Name: "second"}, SwitchDate: "2027-01-11"}
	boundary := time.Date(2027, 1, 10, 18, 30, 0, 0, time.UTC)
	if cfg.location(boundary.Add(-time.Second)).Name != "first" || cfg.location(boundary).Name != "second" {
		t.Fatal("wrong city")
	}
}
func TestLiveBriefing(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_BRIEFING") != "1" {
		t.Skip("external opt-in")
	}
	msg := briefing(t.Context(), time.Now())
	if !strings.Contains(msg, "degrees Celsius") || !strings.Contains(msg, "BBC India headlines") {
		t.Fatal(msg)
	}
}
