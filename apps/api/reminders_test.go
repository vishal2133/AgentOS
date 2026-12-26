package main

import (
	"testing"
	"time"
)

func TestReminderParsing(t *testing.T) {
	now := time.Date(2026, 12, 31, 16, 0, 0, 0, indiaTime)
	for s, want := range map[string]string{"Remind me to study today at 5 PM": "2026-12-31T17:00:00+05:30", "Remind me tomorrow at 12 a.m. to study": "2027-01-01T00:00:00+05:30", "Set a reminder for study at 09:20": "2027-01-01T09:20:00+05:30", "Add task study at 12 PM tomorrow": "2027-01-01T12:00:00+05:30"} {
		step, ok := scheduled(s, now)
		if !ok || step.Due != want || step.Text != "study" {
			t.Errorf("%s: %+v", s, step)
		}
	}
	for _, s := range []string{"today at 3 PM", "at 27:00", "at 9", "at 5:60 PM", "at 13 PM"} {
		step, _ := scheduled("remind me to study "+s, now)
		if step.Control != "invalid" {
			t.Errorf("%s: %+v", s, step)
		}
	}
}

func TestRecurring(t *testing.T) {
	now := time.Date(2026, 12, 25, 16, 0, 0, 0, indiaTime)
	for _, v := range []struct{ s, rule, want string }{
		{"Remind me to exercise every day at 7 AM", "daily", "2026-12-26T07:00:00+05:30"},
		{"Remind me every weekday at 7 AM to exercise", "weekdays", "2026-12-28T07:00:00+05:30"},
		{"Remind me to exercise at 5 PM every Friday", "weekly", "2026-12-25T17:00:00+05:30"},
		{"Remind me to exercise every Monday at 8 AM", "weekly", "2026-12-28T08:00:00+05:30"},
	} {
		step, ok := scheduled(v.s, now)
		if !ok || step.Text != "exercise" || step.Due != v.want || step.Recurrence != v.rule {
			t.Errorf("%s %+v", v.s, step)
		}
	}
	if nextDue(now, now.Add(time.Minute), "weekdays").Weekday() != time.Monday {
		t.Fatal("weekend")
	}
	if d := nextDue(now, now.AddDate(0, 0, 26), "weekly"); d.Weekday() != now.Weekday() || d.Hour() != 16 || !d.After(now.AddDate(0, 0, 26)) {
		t.Fatal("catch up")
	}
	for _, s := range []string{"snooze for 10 minutes", "remind me again in 10 minutes", "snooze task 2 for 10 minutes"} {
		step, ok := taskStep(s)
		if !ok || step.Minutes != 10 {
			t.Error(s)
		}
	}
}
