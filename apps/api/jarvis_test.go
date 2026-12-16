package main

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDesktopGrammar(t *testing.T) {
	for input, want := range map[string]desktopAction{
		"Search channel @NASA for space walks":                      {"Chrome", "https://www.youtube.com/@NASA/search?query=space+walks"},
		"Search for classical music on YouTube":                     {"Chrome", "https://www.youtube.com/results?search_query=classical+music"},
		"https://youtu.be/abcdefghij1":                              {"Chrome", "https://www.youtube.com/watch?v=abcdefghij1"},
		"Hey Jarvis, open calculator.":                              {"Calculator", ""},
		"open notepad":                                              {"Notepad", ""},
		"Open Chrome":                                               {"Chrome", "chrome://newtab/"},
		"Open YouTube":                                              {"Chrome", "https://www.youtube.com/"},
		"Search Google for C++ & Go":                                {"Chrome", "https://www.google.com/search?q=C%2B%2B+%26+Go"},
		"open youtube and search for jazz #1":                       {"Chrome", "https://www.youtube.com/results?search_query=jazz+%231"},
		"Open YouTube channel @NASA":                                {"Chrome", "https://www.youtube.com/@NASA/videos"},
		"Play https://youtu.be/abcdefghij1?si=x":                    {"Chrome", "https://www.youtube.com/watch?v=abcdefghij1"},
		"Play https://www.youtube.com/watch?v=abcdefghij1&list=bad": {"Chrome", "https://www.youtube.com/watch?v=abcdefghij1"},
		"Play https://youtube.com/shorts/abcdefghij1":               {"Chrome", "https://www.youtube.com/watch?v=abcdefghij1"},
	} {
		if got, ok := parseDesktop(input); !ok || got != want {
			t.Errorf("%q got %#v", input, got)
		}
	}
	for _, input := range []string{"open cmd", "open powershell", "open chrome --flag", "open calculator & notepad", "open file:///x", "open https://example.com", "play https://youtube.com.example.org/watch?v=abcdefghij1", "play https://youtu.be/@bad", "open channel ../x", "open youtube channel @name?x", "search youtube for", "search youtube for x\nopen chrome", "search google for \u202ehello", strings.Repeat("a", 241)} {
		if got, ok := parseDesktop(input); ok {
			t.Errorf("accepted %q as %#v", input, got)
		}
	}
}
func TestDesktopReservation(t *testing.T) {
	if _, ok := parseDesktop("open application"); ok {
		t.Fatal("unrecognized app interpreted as video")
	}
	var g desktopGate
	session := []byte("session")
	reserve := func() string {
		return g.reserve(session, []desktopStep{{desktopAction: desktopAction{App: "Calculator"}}})
	}
	old := reserve()
	current := reserve()
	if _, status := g.take(session, old); status != 409 {
		t.Fatal("replaced preview")
	}
	if _, status := g.take([]byte("wrong"), current); status != 409 {
		t.Fatal("different session")
	}
	g.expires = time.Now()
	if _, status := g.take(session, current); status != 409 {
		t.Fatal("expired")
	}
	ticket := reserve()
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, status := g.take(session, ticket); status == 200 {
				successes.Add(1)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("expected one launch")
	}
	if _, status := g.take(session, reserve()); status != 429 {
		t.Fatal("launch burst")
	}
}
func TestDesktopDisabled(t *testing.T) {
	t.Setenv("AGENTOS_JARVIS", "")
	if nativeDesktop() != nil {
		t.Fatal("enabled by default")
	}
	t.Setenv("AGENTOS_JARVIS", "1")
	t.Setenv("AGENTOS_CONTAINER", "1")
	if nativeDesktop() != nil {
		t.Fatal("container access")
	}
	t.Setenv("AGENTOS_CONTAINER", "")
	t.Setenv("AGENTOS_RESTRICTED", "1")
	if nativeDesktop() != nil {
		t.Fatal("demo access")
	}
}
