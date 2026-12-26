package main

import (
	"context"
	"strings"
	"testing"
)

func TestWorkRoutinePlan(t *testing.T) {
	for _, browser := range []string{"Brave", "Chrome"} {
		cmd := "Open AgentOS in VS Code then Open GitHub in " + browser + " then Open Google Calendar in " + browser + " then Open LeetCode in " + browser + " then List my tasks for today"
		steps, ok := parsePlan(cmd)
		if !ok || len(steps) != 5 {
			t.Fatal(cmd, steps)
		}
		var launched []desktopAction
		g := desktopGate{launch: func(action desktopAction) error { launched = append(launched, action); return nil }}
		reports := g.executePlan(context.Background(), steps, func(context.Context, string, int) error { return nil }, func(_ context.Context, s desktopStep) (string, error) {
			if s.Control != "today" || len(launched) != 4 {
				t.Fatal("unexpected review", s)
			}
			return "Task 1. Revise arrays", nil
		})
		if len(reports) != 5 || !strings.Contains(reports[4].Output, "Revise arrays") || launched[0].App != "AgentOS in VS Code" {
			t.Fatal(reports)
		}
		for i, url := range []string{"https://github.com/vishal2133", "https://calendar.google.com/", "https://leetcode.com/"} {
			if launched[i+1] != (desktopAction{App: browser, URL: url}) {
				t.Fatal(launched)
			}
		}
	}
}
