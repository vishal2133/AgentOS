package main

import (
	"agentos.local/api/internal/connected"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

func (a *authAPI) claimAlert(ctx context.Context, p principal, key string, end time.Time) (bool, error) {
	tag, err := a.store.Exec(ctx, "INSERT INTO jarvis_alerts(user_id,alert_key,valid_until) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING", p.owner, key, end)
	return tag.RowsAffected() == 1, err
}

func (a *authAPI) evening(ctx context.Context, p principal, now time.Time) (string, error) {
	if now.Hour() < 18 || now.Hour() >= 21 {
		return "", nil
	}
	var count int
	err := a.store.QueryRow(ctx, "SELECT count(*) FROM jarvis_tasks WHERE user_id=$1 AND NOT completed AND (due_at IS NULL OR due_at<=$2) AND (snoozed_until IS NULL OR snoozed_until<=$2)", p.owner, now).Scan(&count)
	if err != nil || count == 0 {
		return "", err
	}
	ok, err := a.claimAlert(ctx, p, "evening-"+now.Format("2006-01-02"), now.Add(24*time.Hour))
	if err != nil || !ok {
		return "", err
	}
	if count == 1 {
		return "You have one unfinished task. Say list my tasks for today to review it.", nil
	}
	return fmt.Sprintf("You have %d unfinished tasks. Say list my tasks for today to review them.", count), nil
}

func (a *authAPI) proactive(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct{}
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	now := time.Now().In(indiaTime)
	if _, err := a.store.Exec(ctx, "DELETE FROM jarvis_alerts WHERE user_id=$1 AND valid_until<=now()", p.owner); err != nil {
		reject(w, 503)
		return
	}
	ok, err := a.claimAlert(ctx, p, "calendar-poll", now.Add(50*time.Second))
	if err != nil {
		reject(w, 503)
		return
	}
	if !ok {
		respond(w, 200, map[string]string{})
		return
	}
	lookup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	window, fetchErr := connected.ReadWindow(lookup, now)
	var changes []string
	if fetchErr == nil {
		changes, err = a.saveCalendar(ctx, p, window, now)
		if err != nil {
			reject(w, 503)
			return
		}
	}
	linked, linkErr := a.pullLinked(lookup, p, now)
	changes = append(changes, linked...)
	var messages []string
	for _, m := range window.Meetings {
		key := fmt.Sprintf("meeting-%x", sha256.Sum256([]byte(m.ID+m.Start.UTC().Format(time.RFC3339))))
		fresh, err := a.claimAlert(ctx, p, key, m.Start.Add(time.Hour))
		if err != nil {
			reject(w, 503)
			return
		}
		if fresh && !m.Announced {
			messages = append(messages, m.Title+" starts at "+m.Start.Format("3:04 PM")+".")
		}
		if len(messages) == 3 {
			break
		}
	}
	if len(changes) > 0 {
		messages = append(messages, changeSummary(changes))
	}
	if len(messages) == 0 {
		summary, err := a.evening(ctx, p, now)
		if err != nil {
			reject(w, 503)
			return
		}
		if summary != "" {
			messages = append(messages, summary)
		}
	}
	if notice := a.pollPrices(ctx, p); notice != "" {
		messages = append(messages, notice)
	}
	status := ""
	if fetchErr != nil && !errors.Is(fetchErr, os.ErrNotExist) {
		status = "calendar_unavailable"
	} else if linkErr != nil {
		status = "linked_unavailable"
	}
	respond(w, 200, map[string]string{"answer": strings.Join(messages, " "), "status": status})
}
