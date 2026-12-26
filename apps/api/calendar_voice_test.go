package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestVoiceCalendarCommands(t *testing.T) {
	now := time.Date(2026, 12, 25, 16, 0, 0, 0, indiaTime)
	for _, test := range []struct {
		command, action string
		hour            int
	}{
		{"Create an event called Study tomorrow at 5 PM for 45 minutes.", "create", 17},
		{"Schedule a meeting called Study on Monday at 9:30 AM", "create", 9},
		{"Add Study to my calendar tomorrow at 18:30", "create", 18},
		{"Reschedule Study to tomorrow at 6 PM", "move", 18},
		{"Move my meeting called Study tomorrow from 5 PM to 6 PM", "move", 18},
		{"Cancel my event called Study tomorrow at 6 PM", "cancel", 0},
		{"Remove Study from my calendar tomorrow", "cancel", 0},
	} {
		i, msg, ok := parseEvent(test.command, now)
		if !ok || msg != "" || i.change.Title != "Study" || i.change.Action != test.action || i.change.Start.Hour() != test.hour {
			t.Errorf("%s: %+v %s", test.command, i, msg)
		}
		if test.action == "create" {
			step, msg := prepareEvent(t.Context(), i)
			raw, _ := json.Marshal(step)
			if msg != "" || step.Operation != "calendar" || strings.Contains(string(raw), "etag") {
				t.Fatal("preview", string(raw))
			}
		}
	}
	for _, s := range []string{"Create note Study", "Cancel timer", "Cancel reminder 3", "Add task lunch", "Open calendar"} {
		if _, _, ok := parseEvent(s, now); ok {
			t.Error("intercepted", s)
		}
	}
	for _, s := range []string{"Schedule Study today at 1 PM", "Schedule Study tomorrow at 45 PM", "Schedule Study tomorrow at 6", "Schedule Study tomorrow at 6 PM then open calculator"} {
		if _, msg, ok := parseEvent(s, now); !ok || msg == "" {
			t.Error("accepted", s)
		}
	}
}

func TestCalendarNoTitle(t *testing.T) {
	now := time.Date(2026, 12, 25, 16, 0, 0, 0, indiaTime)
	i, msg, ok := parseEvent("Schedule a meeting tomorrow at 5 PM", now)
	if !ok || msg != "" || i.change.Title != "Meeting" || i.change.End.Sub(i.change.Start) != 30*time.Minute {
		t.Fatal("default meeting", i, msg)
	}
	i, msg, ok = parseEvent("Cancel my meeting tomorrow at 5 PM", now)
	if !ok || msg != "" || i.change.Title != "" || !i.exact || i.from.Hour() != 17 {
		t.Fatal("unique time", i, msg)
	}
}
