package main

import (
	"agentos.local/api/internal/connected"
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const clockPattern = "(?:([0-9]{1,2})(?::([0-9]{2}))? *(a\\.?m|p\\.?m)?[.]?)"

var whenLast = regexp.MustCompile("(?i)^(.+?) (?:(today|tomorrow) )?at " + clockPattern + "(?: (today|tomorrow))?$")
var whenFirst = regexp.MustCompile("(?i)^(?:(today|tomorrow) )?at " + clockPattern + "(?: (today|tomorrow))? to (.+)$")
var leadingTo = regexp.MustCompile("(?i)^to ")
var schedulePrefix = regexp.MustCompile("(?i)^(?:remind me |set (?:a )?reminder (?:for )?|(?:add|create) (?:a )?task )")
var syncTask = regexp.MustCompile("(?i)^sync task ([1-9][0-9]{0,8})$")

func scheduled(s string, now time.Time) (desktopStep, bool) {
	if !schedulePrefix.MatchString(s) {
		return desktopStep{}, false
	}
	rest := schedulePrefix.ReplaceAllString(s, "")
	rest = leadingTo.ReplaceAllString(rest, "")
	rest, rule, weekday := repeatSchedule(rest)
	m := whenLast.FindStringSubmatch(rest)
	if first := whenFirst.FindStringSubmatch(rest); first != nil {
		m = []string{"", first[6], first[1], first[2], first[3], first[4], first[5]}
	}
	if m == nil {
		return desktopStep{}, false
	}
	invalid := desktopStep{Operation: "task", Control: "invalid"}
	title := strings.TrimSpace(m[1])
	h, _ := strconv.Atoi(m[3])
	min, _ := strconv.Atoi(m[4])
	period := strings.ToLower(strings.ReplaceAll(m[5], ".", ""))
	if title == "" || utf8.RuneCountInString(title) > 140 || min > 59 || h > 23 || (m[2] != "" && m[6] != "") {
		return invalid, true
	}
	if period != "" {
		if h < 1 || h > 12 {
			return invalid, true
		}
		h %= 12
		if period == "pm" {
			h += 12
		}
	} else if m[4] == "" && h <= 12 {
		return invalid, true
	}
	now = now.In(indiaTime)
	day := strings.ToLower(m[2] + m[6])
	due := time.Date(now.Year(), now.Month(), now.Day(), h, min, 0, 0, indiaTime)
	if day == "tomorrow" || (day == "" && !due.After(now)) {
		due = due.AddDate(0, 0, 1)
	}
	if weekday >= 0 {
		for due.Weekday() != weekday {
			due = due.AddDate(0, 0, 1)
		}
	}
	if rule == "weekdays" {
		for due.Weekday() == time.Saturday || due.Weekday() == time.Sunday {
			due = due.AddDate(0, 0, 1)
		}
	}
	if !due.After(now) {
		return invalid, true
	}
	return desktopStep{Operation: "task", Control: "schedule", Recurrence: rule, Text: title, Due: due.Format(time.RFC3339)}, true
}

func (a *authAPI) syncReminder(ctx context.Context, p principal, n int) (string, error) {
	var title, id, rule string
	var due time.Time
	var done, synced bool
	err := a.store.QueryRow(ctx, "SELECT title, due_at, replace(event_id::text,'-',''), completed,synced,recurrence FROM jarvis_tasks WHERE user_id=$1 AND number=$2 AND event_id IS NOT NULL", p.owner, n).Scan(&title, &due, &id, &done, &synced, &rule)
	if errors.Is(err, pgx.ErrNoRows) {
		return "No calendar reminder for that task.", nil
	}
	if err != nil {
		return "", err
	}
	if synced {
		return "Calendar already synced.", nil
	}
	timed, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	err = connected.ScheduledReminder(timed, id, title, due, done, rule)
	if errors.Is(err, os.ErrNotExist) {
		return "Local only. Connect CalendarWrite to sync.", nil
	}
	if err != nil {
		return fmt.Sprintf("Calendar sync failed. Say sync task %d to retry.", n), nil
	}
	_, err = a.store.Exec(ctx, "UPDATE jarvis_tasks SET synced=true WHERE user_id=$1 AND number=$2 AND completed=$3", p.owner, n, done)
	return "Calendar synced.", err
}

// Acknowledge only after the companion has displayed the notification.
// Disconnects before acknowledgement leave the reminder available on next login.
func (a *authAPI) reminders(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct{ Ack int }
	if !decode(w, r, &in) {
		return
	}
	if in.Ack < 0 {
		reject(w, 400)
		return
	}
	if in.Ack > 0 {
		err := a.ackReminder(r.Context(), p, in.Ack)
		if err != nil {
			reject(w, 503)
			return
		}
		respond(w, 200, map[string]any{})
		return
	}
	var n int
	var title string
	err := a.store.QueryRow(r.Context(), "SELECT number,title FROM jarvis_tasks WHERE user_id=$1 AND "+dueFilter+" ORDER BY least(due_at,snoozed_until),number LIMIT 1", p.owner).Scan(&n, &title)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"number": n, "answer": title})
}
