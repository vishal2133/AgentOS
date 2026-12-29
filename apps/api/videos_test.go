package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBrowserPreference(t *testing.T) {
	for command, browser := range map[string]string{
		"Open browser": "Brave", "Open Brave": "Brave", "Open YouTube": "Brave",
		"Search Google for Chrome extensions": "Brave", "Open YouTube from Chrome": "Chrome",
		"Open Google in Google Chrome": "Chrome", "Open Chrome and search for music": "Chrome",
		"play piano on YouTube using Chrome": "Chrome", "open youtube in brave": "Brave",
	} {
		step, ok := parseStep(command)
		if !ok || step.App != browser {
			t.Errorf("%s: %#v", command, step)
		}
	}
	steps, ok := validateProposal([]string{"Open Chrome", "Open YouTube in Chrome"})
	if !ok {
		t.Fatal("proposal invalid")
	}
	applyBrowserChoice(steps, "open a browser then open youtube")
	if steps[0].URL != "brave://newtab/" || steps[1].App != "Brave" {
		t.Fatal("model override")
	}
	applyBrowserChoice(steps, "open a browser then open youtube from chrome")
	if steps[0].App != "Brave" || steps[1].App != "Chrome" {
		t.Fatal("per-step browser selection")
	}
}
func TestVideoPlan(t *testing.T) {
	steps, valid := parsePlan("open youtube and play ludwig video")
	if !valid || len(steps) != 1 || steps[0].Channel != "ludwig" || steps[0].Pick != 1 || steps[0].App != "Brave" {
		t.Fatal("Ludwig voice command", steps)
	}
	for _, cmd := range []string{"Can you open YouTube and play a Sidemen video?", "Open YouTube and play a Sidemen video", "play Sidemen's latest video on YouTube"} {
		plan, ok := parsePlan(cmd)
		if !ok || len(plan) != 1 || plan[0].Channel != "Sidemen" || plan[0].Pick != 1 || plan[0].App != "Brave" {
			t.Fatal(cmd, plan)
		}
	}
	for _, cmd := range []string{"Open YouTube and play a video of Khan Academy", "Open YouTube then play a video from Khan Academy", "play the latest video by Khan Academy on YouTube"} {
		plan, ok := parsePlan(cmd)
		if !ok || len(plan) != 1 || plan[0].Channel != "Khan Academy" || plan[0].App != "Brave" || plan[0].Pick != 1 {
			t.Fatal(cmd, plan)
		}
	}
	named, valid := parseStep("open youtube and play algebra from Khan Academy in Chrome")
	if !valid || named.App != "Chrome" || named.Channel != "Khan Academy" || named.Topic != "algebra" {
		t.Fatal(named)
	}
	steps, ok := parsePlan("Search YouTube for piano then play the second video in Chrome")
	if !ok || len(steps) != 1 || steps[0].Pick != 2 || steps[0].App != "Chrome" {
		t.Fatal(steps)
	}
	if _, ok := videoStep("Play the sixth video for piano on YouTube"); ok {
		t.Fatal("unsupported rank")
	}
	for text, want := range map[string]struct {
		rank   int
		suffix string
	}{
		"Play the latest video from @NASA":                   {1, "/@NASA/videos"},
		"Play the second video for piano lessons on YouTube": {2, "/results?search_query=piano+lessons"},
		"Search YouTube for space and play the third result": {3, "/results?search_query=space"},
		"Play moon landing from @NASA on YouTube":            {1, "/@NASA/search?query=moon+landing"},
	} {
		step, ok := parseStep(text)
		if !ok || step.Pick != want.rank || !strings.HasSuffix(step.URL, want.suffix) {
			t.Fatal(text, step)
		}
	}
	step, _ := parseStep("play guitar on youtube")
	id := "abcdefghij1"
	calls := 0
	g := desktopGate{resolve: func(context.Context, desktopStep) (string, error) { return id, nil }, launch: func(action desktopAction) error {
		calls++
		if action.App != "Brave" || action.URL != "https://www.youtube.com/watch?v=abcdefghij1" {
			t.Fatal(action)
		}
		return nil
	}}
	audit := func(context.Context, string, int) error { return nil }
	if g.execute(t.Context(), []desktopStep{step}, audit)[0].Status != "completed" {
		t.Fatal("selection failed")
	}
	id = "../invalid!"
	if g.execute(t.Context(), []desktopStep{step}, audit)[0].Status != "failed" || calls != 1 {
		t.Fatal("untrusted destination")
	}
}
func TestDescriptiveVideo(t *testing.T) {
	for _, cmd := range []string{"open YouTube and play a Sidemen hide and seek video.", "Play a Sidemen hide and seek video on YouTube"} {
		steps, ok := parsePlan(cmd)
		if !ok || len(steps) != 1 || steps[0].Channel != "" || steps[0].Pick != 1 || steps[0].URL != "https://www.youtube.com/results?search_query=Sidemen+hide+and+seek" {
			t.Fatal(cmd, steps)
		}
	}
	if os.Getenv("AGENTOS_TEST_VIDEO") == "1" {
		steps, _ := parsePlan("open YouTube and play a Sidemen hide and seek video.")
		id, err := resolveVideo(t.Context(), steps[0])
		if err != nil || !videoID.MatchString(id) {
			t.Fatal(err)
		}
		t.Log("Selected", id)
	}
}
func TestLiveLudwigPlayback(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_LUDWIG_PLAYBACK") != "1" {
		t.Skip("opens a YouTube video in Brave")
	}
	steps, ok := parsePlan("open youtube and play ludwig video")
	if !ok || len(steps) != 1 || steps[0].App != "Brave" || steps[0].Channel != "ludwig" || steps[0].Pick != 1 {
		t.Fatal(steps)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	g := desktopGate{launch: launchDesktop, resolve: resolveVideo}
	results := g.execute(ctx, steps, func(_ context.Context, event string, _ int) error {
		t.Log(event)
		return nil
	})
	t.Log(results)
	if len(results) != 1 || results[0].Status != "completed" {
		t.Fatal("launch failed")
	}
}

func TestLiveBraveSelection(t *testing.T) {
	if os.Getenv("AGENTOS_TEST_VIDEO") != "1" {
		t.Skip("external opt-in")
	}
	for _, command := range []string{"Open YouTube and play Sidemen Hide and Seek", "Can you open YouTube and play a Sidemen video?", "Open YouTube and play a video of Khan Academy", "Open YouTube and play algebra from Khan Academy", "Play the latest video from @NASA", "Play the second video for piano lessons on YouTube"} {
		step, _ := parseStep(command)
		ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
		id, err := resolveVideo(ctx, step)
		cancel()
		if err != nil || !videoID.MatchString(id) {
			t.Error(command, err)
		} else {
			t.Log(command, id)
		}
	}
}
