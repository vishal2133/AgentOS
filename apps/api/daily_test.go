package main

import "testing"

func TestDailyDestinations(t *testing.T) {
	for _, s := range []string{"take a screenshot", "minimize all windows", "restore windows", "set brightness to 50 percent"} {
		step, ok := parseStep(s)
		if !ok || step.Operation != "system" {
			t.Fatal(s)
		}
		if _, ok := validateProposal([]string{s}); ok {
			t.Fatal("AI-generated system command")
		}
	}
	for _, s := range []string{"set brightness to 101%", "take a screenshot and email it", "set brightness to 0%"} {
		if _, ok := parseStep(s); ok {
			t.Fatal(s)
		}
	}
	if got := dailyDestination("Search Spotify for jazz & soul"); got != "https://open.spotify.com/search/jazz%20&%20soul" {
		t.Fatal(got)
	}
	for command, want := range map[string]desktopAction{
		"Open AgentOS":                    {"Brave", "http://127.0.0.1:5173/"},
		"Open Agent OS dashboard":         {"Brave", "http://127.0.0.1:5173/"},
		"Open AgentOS in Chrome":          {"Chrome", "http://127.0.0.1:5173/"},
		"Open Agent OS in VS Code":        {"AgentOS in VS Code", ""},
		"Open chess":                      {"Brave", "https://www.chess.com/play"},
		"Open Net Mirror":                 {"Brave", "https://net11.cc/home"},
		"Open Netmirror":                  {"Brave", "https://net11.cc/home"},
		"Open GitHub":                     {"Brave", "https://github.com/vishal2133"},
		"Open my Leeetcode":               {"Brave", "https://leetcode.com/"},
		"Open my Leet Code":               {"Brave", "https://leetcode.com/"},
		"Open my mails":                   {"Brave", "https://mail.google.com/mail/u/0/#inbox"},
		"Let's watch some anime":          {"Brave", "https://hianime.lu/homepage"},
		"Lets watch some anime in Chrome": {"Chrome", "https://hianime.lu/homepage"},
		"Open my downloads":               {"Downloads", ""},
		"Open my calendar":                {"Brave", "https://calendar.google.com/"},
		"Open Git Hub in Chrome":          {"Chrome", "https://github.com/vishal2133"},
		"Search GitHub for Go & AI":       {"Brave", "https://github.com/search?type=repositories&q=Go+%26+AI"},
		"Find C++ on Stack Overflow":      {"Brave", "https://stackoverflow.com/search?q=C%2B%2B"},
		"Search Leet Code for two sum":    {"Brave", "https://leetcode.com/problemset/?search=two+sum"},
	} {
		step, ok := parseStep(command)
		if !ok || step.desktopAction != want {
			t.Errorf("%s: %#v", command, step)
		}
	}
	for _, raw := range []string{"open VS Code --install-extension", "open downloads ../", "open github.com.example.com", "open agentos in vscode --user-data-dir"} {
		if _, ok := parseStep(raw); ok {
			t.Fatal(raw)
		}
	}
}
