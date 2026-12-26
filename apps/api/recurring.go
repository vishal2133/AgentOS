package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var repeatPhrase = regexp.MustCompile("(?i)\\b(every day|daily|every weekday|weekdays|weekly|every week|every (sunday|monday|tuesday|wednesday|thursday|friday|saturday))\\b")
var snoozePhrase = regexp.MustCompile("(?i)^(?:snooze(?: (?:it|that|(?:the |my |this )?reminder|task ([1-9][0-9]{0,8})))?(?: for)?|remind me again in) ([1-9][0-9]{0,3}) (minutes?|hours?)$")
var cancelSeries = regexp.MustCompile("(?i)^(?:cancel|stop) (?:recurring )?(?:reminder|task) (?:number )?([1-9][0-9]{0,8})$")

func repeatSchedule(rest string) (string, string, time.Weekday) {
	match := repeatPhrase.FindStringIndex(rest)
	if match == nil {
		return rest, "", -1
	}
	after := strings.TrimSpace(rest[match[1]:])
	if after != "" && !strings.HasPrefix(strings.ToLower(after), "at ") {
		return rest, "", -1
	}
	m := repeatPhrase.FindStringSubmatch(rest)
	rule := "weekly"
	var weekday time.Weekday = -1
	switch strings.ToLower(m[1]) {
	case "every day", "daily":
		rule = "daily"
	case "every weekday", "weekdays":
		rule = "weekdays"
	default:
		for d := time.Sunday; d <= time.Saturday; d++ {
			if strings.EqualFold(m[2], d.String()) {
				weekday = d
			}
		}
	}
	before := strings.TrimSpace(rest[:match[0]])
	if strings.EqualFold(m[1], "weekdays") {
		before = strings.TrimSuffix(before, " on")
	}
	return strings.TrimSpace(before + " " + after), rule, weekday
}

func nextDue(due, now time.Time, rule string) time.Time {
	if rule == "" {
		return due
	}
	d := due.In(indiaTime)
	n := now.In(indiaTime)
	next := time.Date(n.Year(), n.Month(), n.Day(), d.Hour(), d.Minute(), d.Second(), 0, indiaTime)
	if !next.After(n) {
		next = next.AddDate(0, 0, 1)
	}
	for (rule == "weekly" && next.Weekday() != d.Weekday()) || (rule == "weekdays" && (next.Weekday() == time.Saturday || next.Weekday() == time.Sunday)) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

func snoozeCommand(s string) (desktopStep, bool) {
	if m := cancelSeries.FindStringSubmatch(s); m != nil {
		return desktopStep{Operation: "task", Control: "complete", Text: m[1]}, true
	}
	m := snoozePhrase.FindStringSubmatch(s)
	if m == nil {
		return desktopStep{}, false
	}
	minutes, _ := strconv.Atoi(m[2])
	if strings.HasPrefix(strings.ToLower(m[3]), "hour") {
		minutes *= 60
	}
	if minutes > 1440 {
		return desktopStep{Operation: "task", Control: "invalid"}, true
	}
	return desktopStep{Operation: "task", Control: "snooze", Text: m[1], Minutes: minutes}, true
}
func (a *authAPI) snooze(ctx context.Context, p principal, s desktopStep) (string, error) {
	if s.Minutes < 1 || s.Minutes > 1440 {
		return "Choose one minute to 24 hours.", nil
	}
	target, _ := strconv.Atoi(s.Text)
	var n int
	err := a.store.QueryRow(ctx, `UPDATE jarvis_tasks SET snoozed_until=now()+$3::int*interval '1 minute'
 WHERE user_id=$1 AND NOT completed AND number=(
 SELECT number FROM jarvis_tasks WHERE user_id=$1 AND NOT completed AND due_at IS NOT NULL
 AND (($2::bigint=0 AND notified_at>=now()-interval '24 hours') OR number=$2)
 AND notified_at IS NOT NULL ORDER BY notified_at DESC,number DESC LIMIT 1)
 RETURNING number`, p.owner, target, s.Minutes).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return "No recent task reminder to snooze.", nil
	}
	return fmt.Sprintf("Snoozed task %d for %d minutes.", n, s.Minutes), err
}

const dueFilter = "NOT completed AND ((due_at<=now() AND (notified_at IS NULL OR recurrence<>'')) OR snoozed_until<=now())"

func (a *authAPI) ackReminder(ctx context.Context, p principal, n int) error {
	tx, err := a.store.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var due, now time.Time
	var rule string
	err = tx.QueryRow(ctx, "SELECT due_at,now(),recurrence FROM jarvis_tasks WHERE user_id=$1 AND number=$2 AND "+dueFilter+" FOR UPDATE", p.owner, n).Scan(&due, &now, &rule)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !due.After(now) {
		due = nextDue(due, now, rule)
	}
	_, err = tx.Exec(ctx, "UPDATE jarvis_tasks SET notified_at=now(),due_at=$3,snoozed_until=NULL WHERE user_id=$1 AND number=$2", p.owner, n, due)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
