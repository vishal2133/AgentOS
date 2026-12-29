package main

import (
	"strings"
	"testing"
	"time"
)

func TestPageContext(t *testing.T) {
	now := time.Now()
	var p pageContext
	stamp := "v" + strings.Repeat("a", 64)
	p.bind([]byte("alice"), now)
	body, err := p.accept(stamp + "\r\nYouTube results. OK\nvideo")
	if err != nil || body != "YouTube results. OK\nvideo" {
		t.Fatal(body, err)
	}
	p.bind([]byte("alice"), now.Add(time.Minute))
	if p.stamp != stamp {
		t.Fatal("lost context")
	}
	p.bind([]byte("bob"), now)
	if p.stamp != "" {
		t.Fatal("session leak")
	}
	p.accept(stamp + "\nOK")
	p.bind([]byte("bob"), p.until)
	if p.stamp != "" {
		t.Fatal("expired")
	}
	if _, err = p.accept("bad\nOK"); err == nil {
		t.Fatal("invalid stamp")
	}
}
func TestPageFollowup(t *testing.T) {
	for phrase, want := range map[string]string{"Open the third one": "result3", "find something more recent": "recentweek", "go back": "browserback", "show newer videos": "recentweek"} {
		steps, ok := parsePlan(phrase)
		if !ok || len(steps) != 1 || steps[0].Control != want {
			t.Error(phrase, steps)
		}
		if _, ok := validateProposal([]string{phrase}); ok {
			t.Error("planner", phrase)
		}
	}
}
