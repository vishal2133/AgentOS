package main

import (
	"agentos.local/api/internal/connected"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPhoneCalendar(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, indiaTime)
	w := connected.CalendarWindow{Until: now.AddDate(0, 0, 7)}
	prev, changes := calendarChanges(calendarSnapshot{}, w, now)
	if len(changes) > 0 {
		t.Fatal("initial noise")
	}
	item := connected.CalendarEntry{ID: "private-id", Title: "meeting-title", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), Revision: "a"}
	w.Entries = []connected.CalendarEntry{item}
	prev, changes = calendarChanges(prev, w, now)
	if len(changes) != 1 || !strings.Contains(changes[0], "Added") {
		t.Fatal(changes)
	}
	raw, _ := json.Marshal(prev)
	if strings.Contains(string(raw), item.Title) || strings.Contains(string(raw), item.ID) {
		t.Fatal("stored calendar text")
	}
	if _, changes = calendarChanges(prev, w, now); len(changes) > 0 {
		t.Fatal("duplicate")
	}
	w.Entries[0].Revision = "b"
	w.Entries[0].Start = now.Add(90 * time.Minute)
	prev, changes = calendarChanges(prev, w, now)
	if len(changes) != 1 || !strings.Contains(changes[0], "10:30 AM") {
		t.Fatal(changes)
	}
	w.Entries = nil
	if _, changes = calendarChanges(prev, w, now); len(changes) != 1 || !strings.Contains(changes[0], "left") {
		t.Fatal("missing removal")
	}
	if _, changes = calendarChanges(prev, w, item.End); len(changes) != 0 {
		t.Fatal("natural expiry")
	}
	for _, s := range []string{"Whats on my calendar tomorrow?", "What is on my calendar tomorrow", "What's on my calendar tomorrow?", "Read my schedule for today", "Check my calendar"} {
		step, ok := taskStep(s)
		if !ok || step.Control != "agenda" {
			t.Fatal(s)
		}
	}
}
