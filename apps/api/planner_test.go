package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPlanValidation(t *testing.T) {
	for _, bad := range [][]string{nil, {"open Calculator", "delete file X"}, {"open calculator then open Chrome"}, {"read file ../secret"}, {"Open Chrome\nOpen Notepad"}, {"Open Calculator", "Open Calculator", "Open Calculator", "Open Calculator", "Open Calculator", "Open Calculator"}} {
		if steps, ok := validateProposal(bad); ok || steps != nil {
			t.Fatal("accepted invalid proposal")
		}
	}
	steps, ok := validateProposal([]string{"Create folder Study", "create note Study/Plan saying revise arrays"})
	if !ok || len(steps) != 2 || steps[1].Path != "Study/Plan.txt" {
		t.Fatal(steps)
	}
}
func TestLiveLocalPlanner(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_PLANNER") != "1" {
		t.Skip("local Qwen opt-in")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	commands, err := localProposal(ctx, "I need a folder named Travel and a note called Packing inside it reminding me to bring a passport.")
	if err != nil {
		t.Fatal(err)
	}
	steps, ok := validateProposal(commands)
	if !ok || len(steps) != 2 || steps[0].Operation != "mkdir" || steps[0].Path != "Travel" || steps[1].Operation != "create" || steps[1].Path != "Travel/Packing.txt" || !strings.Contains(strings.ToLower(steps[1].Text), "passport") {
		t.Fatal(commands)
	}
}
