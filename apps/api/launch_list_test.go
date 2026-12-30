package main

import (
	"context"
	"errors"
	"testing"
)

func TestLaunchList(t *testing.T) {
	for _, q := range []string{"Open VS Code, GitHub and LeetCode", "Open VS Code and open GitHub then launch LeetCode", "Open VS Code, GitHub, and LeetCode"} {
		a, ok := parsePlan(q)
		if !ok || len(a) != 3 || a[0].App != "VS Code" || a[1].URL != "https://github.com/vishal2133" || a[2].URL != "https://leetcode.com/" {
			t.Fatal(q, a)
		}
	}
	a, ok := launchList("Open my project, GitHub and review my pending tasks")
	if !ok || len(a) != 3 || a[2].Control != "today" {
		t.Fatal(a)
	}
	for _, q := range []string{"Open Calculator and delete files", "Open Calculator and read my screen", "Open github, gmail, calculator, downloads, notepad and youtube", "search google for cats and dogs"} {
		if _, ok := launchList(q); ok {
			t.Fatal(q)
		}
	}
	steps, _ := launchList("Open Calculator, Notepad and VS Code")
	calls := 0
	g := desktopGate{launch: func(desktopAction) error {
		calls++
		if calls == 2 {
			return errors.New("offline")
		}
		return nil
	}}
	r := g.execute(t.Context(), steps, func(context.Context, string, int) error { return nil })
	if calls != 2 || len(r) != 2 || r[1].Status != "failed" {
		t.Fatal(r)
	}
}

func TestPersonalRoutineDestinations(t *testing.T) {
	for _, cmd := range []string{
		"open leetcode and agentos",
		"open my project and github",
		"open gmail and google calendar and review my tasks",
		"open youtube and chess",
		"open google calendar and gmail and review my tasks",
		"open news, anime and netmirror",
		"open gmail and google drive",
		"open news and gmail",
		"open youtube music and youtube",
		"open amazon and flipkart",
		"open workouts and google calendar",
		"open google sheets and calculator",
		"open google maps and google travel and google calendar",
		"open google calendar and review my tasks",
	} {
		if _, ok := launchList(cmd); !ok {
			t.Error(cmd)
		}
	}
}
