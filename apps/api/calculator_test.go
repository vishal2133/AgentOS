package main

import (
	"context"
	"strings"
	"testing"
)

func TestSpeechCalculator(t *testing.T) {
	steps, ok := parsePlan("Open Calculator and calculate 6 into 8 into 9 into 100 into 69 plus 66 plus 88")
	if !ok || len(steps) != 1 || steps[0].App != "Calculator" || steps[0].Operation != "calculate" {
		t.Fatal(steps)
	}
	launches := 0
	g := desktopGate{launch: func(a desktopAction) error { launches++; return nil }}
	result := g.execute(t.Context(), steps, func(context.Context, string, int) error { return nil })
	if launches != 1 || result[0].Output != "The answer is 2980954." {
		t.Fatal(result)
	}
	for q, want := range map[string]string{"Calculate 2 plus 3 times 4": "14", "What is 0.1 + 0.2?": "0.3", "Calculate -6 divided by 3": "-2", "calculate 12 x 10 minus 1": "119"} {
		step, ok := parseStep(q)
		if !ok || step.App != "" || step.Text != "The answer is "+want+"." {
			t.Error(q, step)
		}
	}
	for _, q := range []string{"calculate 1 divided by 0", "calculate 1+2; launch", "calculate 2 2", "calculate 4++2", "calculate 100-"} {
		if _, ok := parseStep(q); ok {
			t.Error(q)
		}
	}
}

func TestFirstTitle(t *testing.T) {
	for _, q := range []string{"Open the video Sidemen Hide and Seek", "Open Sidemen Hide and Seek on YouTube", "Search YouTube for Sidemen Hide and Seek and play it", "Play the video titled Sidemen Hide and Seek"} {
		s, ok := parseStep(q)
		if !ok || s.Pick != 1 || !strings.HasSuffix(s.URL, "search_query=Sidemen+Hide+and+Seek") {
			t.Fatal(q, s)
		}
	}
	s, ok := parseStep("Play Despacito in Chrome")
	if !ok || s.App != "Chrome" || s.Pick != 1 || !strings.HasSuffix(s.URL, "search_query=Despacito") {
		t.Fatal(s)
	}
	for _, q := range []string{"Open YouTube and play Sidemen Hide and Seek", "Can you play Sidemen Hide and Seek on YouTube?", "Search YouTube for Sidemen Hide and Seek then play the first one", "Play Sidemen Hide and Seek", "Open YouTube and search for Sidemen Hide and Seek and play the first video"} {
		plan, ok := parsePlan(q)
		if !ok || len(plan) != 1 || plan[0].Pick != 1 || plan[0].App != "Brave" || !strings.HasSuffix(plan[0].URL, "search_query=Sidemen+Hide+and+Seek") {
			t.Errorf("%s: %#v", q, plan)
		}
	}
}
