package main

import (
	"os"
	"strings"
	"testing"
)

func TestVisionRouting(t *testing.T) {
	for q, c := range map[string]string{"Read my entire screen": "read", "Explain the error on my screen": "analyze", "Where should I click on my screen?": "analyze", "Look at my screen and explain this diagram": "analyze"} {
		steps, ok := parsePlan(q)
		if !ok || len(steps) != 1 || steps[0].Operation != "vision" || steps[0].Control != c {
			t.Errorf("%s %#v", q, steps)
		}
		if _, ok := validateProposal([]string{q}); ok {
			t.Error("planner capture")
		}
	}
	for _, q := range []string{"read my screen then open calculator", "what is a screen", "open YouTube", "how do I take a screenshot"} {
		if steps, ok := parsePlan(q); ok && steps[0].Operation == "vision" {
			t.Error(q)
		}
	}
}
func TestLocalVisionFixture(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_VISION") != "1" {
		t.Skip("requires Windows OCR and Ollama")
	}
	shot, err := captureScreen(t.Context(), "fixture")
	if err != nil || !strings.Contains(shot.Text, "missing config") {
		t.Fatal("OCR failed", err)
	}
	shot.Question = "What color and shape is visible and what caused the build to fail?"
	a, err := analyzeScreen(t.Context(), shot)
	t.Log(a, err)
	if !strings.Contains(strings.ToLower(a), "red") || !strings.Contains(strings.ToLower(a), "circle") {
		t.Fatal("vision failed")
	}
}
