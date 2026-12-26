package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"agentos.local/api/internal/connected"
	"github.com/jackc/pgx/v5"
)

// Only fingerprints and event bounds survive a poll. Phone-created events
// remain calendar entries and never become executable commands or tasks.
type calendarStamp struct {
	Revision   string
	Start, End int64
	AllDay     bool
}
type calendarSnapshot struct {
	Until  int64
	Events map[string]calendarStamp
}

func calendarChanges(previous calendarSnapshot, window connected.CalendarWindow, now time.Time) (calendarSnapshot, []string) {
	next := calendarSnapshot{window.Until.Unix(), map[string]calendarStamp{}}
	var messages []string
	for _, item := range window.Entries {
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(item.ID)))
		stamp := calendarStamp{item.Revision, item.Start.Unix(), item.End.Unix(), item.AllDay}
		next.Events[key] = stamp
		if previous.Until == 0 {
			continue
		}
		old, exists := previous.Events[key]
		if exists && old == stamp {
			continue
		}
		if !exists && stamp.Start >= previous.Until {
			continue
		}
		action := "Added"
		if exists {
			action = "Updated"
		}
		when := item.Start.Format("Monday, 2 January at 3:04 PM")
		if item.AllDay {
			when = item.Start.Format("Monday, 2 January") + ", all day"
		}
		messages = append(messages, action+" on your calendar. "+item.Title+", "+when+".")
	}
	var removed []calendarStamp
	for key, old := range previous.Events {
		if _, ok := next.Events[key]; !ok && old.End > now.Unix() && old.Start < next.Until {
			removed = append(removed, old)
		}
	}
	sort.Slice(removed, func(i, j int) bool { return removed[i].Start < removed[j].Start })
	for _, stamp := range removed {
		layout := "Monday, 2 January at 3:04 PM"
		if stamp.AllDay {
			layout = "Monday, 2 January"
		}
		messages = append(messages, "An event on "+time.Unix(stamp.Start, 0).In(indiaTime).Format(layout)+" left your seven-day schedule.")
	}
	return next, messages
}

func (a *authAPI) saveCalendar(ctx context.Context, p principal, w connected.CalendarWindow, now time.Time) ([]string, error) {
	var raw []byte
	var prev calendarSnapshot
	err := a.store.QueryRow(ctx, "SELECT snapshot FROM jarvis_calendar_state WHERE user_id=$1", p.owner).Scan(&raw)
	if err == nil {
		if err = json.Unmarshal(raw, &prev); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	next, changes := calendarChanges(prev, w, now)
	// A change announcement already includes the new meeting time.
	// Claim its ordinary heads-up too so it won't repeat on the next poll.
	for i, m := range w.Meetings {
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(m.ID)))
		if prev.Until != 0 && m.Start.Unix() < prev.Until && prev.Events[key] != next.Events[key] {
			w.Meetings[i].Announced = true
		}
	}
	raw, err = json.Marshal(next)
	if err != nil {
		return nil, err
	}
	_, err = a.store.Exec(ctx, "INSERT INTO jarvis_calendar_state(user_id,snapshot) VALUES($1,$2) ON CONFLICT(user_id) DO UPDATE SET snapshot=EXCLUDED.snapshot", p.owner, raw)
	return changes, err
}

type linkedTask struct {
	Number          int
	ID, Title, Rule string
	Due             time.Time
	Last            *time.Time
}

func (a *authAPI) applyLinked(ctx context.Context, p principal, t linkedTask, v connected.LinkedReminder) (string, error) {
	if v.Cancelled {
		v.Title = t.Title
		v.Due = t.Due
	}
	changed := v.Due.Unix() != t.Due.Unix()
	tag, err := a.store.Exec(ctx, `UPDATE jarvis_tasks SET calendar_checked_at=now(),title=$4,due_at=$5,completed=$6,
 notified_at=CASE WHEN $7 AND recurrence='' THEN NULL ELSE notified_at END,
 snoozed_until=CASE WHEN $6 OR ($7 AND recurrence='') THEN NULL ELSE snoozed_until END
 WHERE user_id=$1 AND number=$2 AND replace(event_id::text,'-','')=$3 AND synced AND NOT completed AND due_at=$8 AND notified_at IS NOT DISTINCT FROM $9`, p.owner, t.Number, t.ID, v.Title, v.Due, v.Cancelled, changed, t.Due, t.Last)
	if err != nil || tag.RowsAffected() == 0 {
		return "", err
	}
	if v.Cancelled {
		return fmt.Sprintf("Reminder %d was removed from Google Calendar and stopped.", t.Number), nil
	}
	if changed || v.Title != t.Title {
		return fmt.Sprintf("Reminder %d updated for %s.", t.Number, v.Due.In(indiaTime).Format("2 January at 3:04 PM")), nil
	}
	return "", nil
}

func (a *authAPI) pullLinked(ctx context.Context, p principal, now time.Time) ([]string, error) {
	rows, err := a.store.Query(ctx, `SELECT number,replace(event_id::text,'-',''),title,recurrence,due_at,notified_at
 FROM jarvis_tasks WHERE user_id=$1 AND synced AND NOT completed AND event_id IS NOT NULL
 ORDER BY calendar_checked_at NULLS FIRST,due_at,number LIMIT 6`, p.owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []linkedTask
	for rows.Next() {
		var t linkedTask
		if err = rows.Scan(&t.Number, &t.ID, &t.Title, &t.Rule, &t.Due, &t.Last); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	if err = rows.Err(); err != nil || len(tasks) == 0 {
		return nil, err
	}
	token, err := connected.Token(ctx, "calendarwrite")
	if err != nil {
		return nil, err
	}
	var messages []string
	var failed error
	for _, t := range tasks {
		v, e := connected.ReadLinked(ctx, token, t.ID, t.Rule != "", now, t.Due, t.Last)
		if e != nil {
			failed = e
			if _, err = a.store.Exec(ctx, "UPDATE jarvis_tasks SET calendar_checked_at=now() WHERE user_id=$1 AND number=$2", p.owner, t.Number); err != nil {
				return messages, err
			}
			continue
		}
		msg, e := a.applyLinked(ctx, p, t, v)
		if e != nil {
			return messages, e
		}
		if msg != "" {
			messages = append(messages, msg)
		}
	}
	return messages, failed
}

func changeSummary(messages []string) string {
	if len(messages) > 3 {
		return strings.Join(messages[:3], " ") + fmt.Sprintf(" Plus %d more calendar changes.", len(messages)-3)
	}
	return strings.Join(messages, " ")
}
