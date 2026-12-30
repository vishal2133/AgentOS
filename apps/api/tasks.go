package main

import (
	"agentos.local/api/internal/connected"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var agendaRequest = regexp.MustCompile("(?i)^(?:what(?:['’]?s| is) (?:on )?my|read my|check my|list my) (?:google )?(?:calendar|schedule|agenda)(?: (?:for )?(today|tomorrow))?$")
var taskAdd = regexp.MustCompile(`(?i)^(?:add (?:a )?task|create (?:a )?task|add to my to[ -]?do list)[: ,]+(.+)$`)
var taskNumber = regexp.MustCompile(`(?i)^(complete|reopen|mark) task (?:number )?([1-9][0-9]{0,8})(?: as)?(?: done| complete| completed)?$`)

func taskStep(raw string) (desktopStep, bool) {
	s := strings.TrimRight(spokenRequest.ReplaceAllString(raw, ""), ".!?")
	if step, ok := financeStep(s); ok {
		return step, true
	}
	step := desktopStep{Operation: "task"}
	if m := agendaRequest.FindStringSubmatch(s); m != nil {
		step.Control = "agenda"
		step.Text = strings.ToLower(m[1])
		return step, true
	}
	if snooze, ok := snoozeCommand(s); ok {
		return snooze, true
	}
	if scheduledStep, ok := scheduled(s, time.Now()); ok {
		return scheduledStep, true
	}
	if m := syncTask.FindStringSubmatch(s); m != nil {
		step.Control = "sync"
		step.Text = m[1]
		return step, true
	}
	switch strings.ToLower(s) {
	case "list today's tasks", "list my tasks for today", "what are my tasks for today", "show today's tasks", "today's tasks", "list my tasks today", "show my tasks for today":
		step.Control = "today"
	case "list tomorrow's tasks", "list my tasks for tomorrow", "what are my tasks for tomorrow", "tomorrow's tasks":
		step.Control = "tomorrow"
	case "list tasks", "show my tasks", "list my tasks", "what are my tasks", "read my to do list", "what's on my to do list", "pending tasks":
		step.Control = "list"
	case "good morning", "good afternoon", "good evening":
		step.Control = "briefing"
		step.Text = strings.ToLower(s)
	case "daily briefing", "give me my daily briefing", "give me a daily briefing", "morning briefing":
		step.Control = "list"
	default:
		if m := taskAdd.FindStringSubmatch(s); m != nil {
			step.Control = "add"
			step.Text = strings.TrimSpace(m[1])
			if step.Text == "" || utf8.RuneCountInString(step.Text) > 140 {
				return desktopStep{}, false
			}
		} else if m := taskNumber.FindStringSubmatch(s); m != nil {
			step.Control = "complete"
			if strings.EqualFold(m[1], "reopen") {
				step.Control = "reopen"
			}
			step.Text = m[2]
		} else {
			return desktopStep{}, false
		}
	}
	return step, true
}

func (a *authAPI) personalTask(ctx context.Context, p principal, s desktopStep) (string, error) {
	switch s.Control {
	case "expenses_tools", "expense", "expenses_today", "expenses_yesterday", "expenses_month", "prices":
		return a.finance(ctx, p, s)
	case "agenda":
		timed, cancel := context.WithTimeout(ctx, 9*time.Second)
		defer cancel()
		now := time.Now().In(indiaTime)
		tomorrow := s.Text == "tomorrow"
		if tomorrow {
			now = time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, indiaTime)
		}
		answer := connected.Calendar(timed, now)
		if answer == "" {
			return "Connect Google Calendar first.", nil
		}
		if tomorrow {
			answer = strings.Replace(answer, "No more calendar events today.", "No calendar events tomorrow.", 1)
		}
		return answer, nil
	case "snooze":
		return a.snooze(ctx, p, s)
	case "invalid":
		return "Choose a future time, like tomorrow at 5 PM.", nil
	case "sync":
		n, _ := strconv.Atoi(s.Text)
		return a.syncReminder(ctx, p, n)
	case "schedule":
		due, err := time.Parse(time.RFC3339, s.Due)
		if err != nil || !due.After(time.Now()) {
			return "That time has passed. Choose a future time.", nil
		}
		var n int
		err = a.store.QueryRow(ctx, `INSERT INTO jarvis_tasks(user_id,number,title,due_at,event_id,recurrence)
 SELECT $1,COALESCE(max(number),0)+1,$2,$3,gen_random_uuid(),$4 FROM jarvis_tasks WHERE user_id=$1 RETURNING number`, p.owner, s.Text, due, s.Recurrence).Scan(&n)
		if err != nil {
			return "", err
		}
		result, err := a.syncReminder(ctx, p, n)
		if s.Recurrence != "" {
			result = "Repeats " + s.Recurrence + ". " + result
		}
		return fmt.Sprintf("Task %d. %s. Reminder set for %s IST. %s", n, s.Text, due.In(indiaTime).Format("2 January at 3:04 PM"), result), err
	case "add":
		var n int
		err := a.store.QueryRow(ctx, `INSERT INTO jarvis_tasks(user_id,number,title)
   SELECT $1,COALESCE(max(number),0)+1,$2 FROM jarvis_tasks WHERE user_id=$1
   RETURNING number`, p.owner, s.Text).Scan(&n)
		return fmt.Sprintf("Added task %d. %s", n, s.Text), err
	case "complete", "reopen":
		done := s.Control == "complete"
		tag, err := a.store.Exec(ctx, `UPDATE jarvis_tasks SET completed=$3, snoozed_until=NULL,
 synced=CASE WHEN completed<>$3 THEN false ELSE synced END,
 event_id=CASE WHEN completed AND NOT $3 AND due_at IS NOT NULL THEN gen_random_uuid() ELSE event_id END
 WHERE user_id=$1 AND number=$2::text::bigint`, p.owner, s.Text, done)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			return "I couldn't find that task number.", nil
		}
		n, _ := strconv.Atoi(s.Text)
		result, err := a.syncReminder(ctx, p, n)
		if result == "No calendar reminder for that task." {
			result = ""
		}
		if done {
			return "Task " + s.Text + " completed. " + result, err
		}
		return "Task " + s.Text + " reopened. " + result, err
	case "list", "briefing", "today", "tomorrow":
		now := time.Now().In(indiaTime)
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, indiaTime)
		if s.Control == "tomorrow" {
			start = start.AddDate(0, 0, 1)
		}
		rows, err := a.store.Query(ctx, `WITH pending AS (SELECT number,title,recurrence,
 CASE WHEN snoozed_until IS NOT NULL AND recurrence='' THEN snoozed_until
 ELSE least(snoozed_until,due_at) END AS due_at FROM jarvis_tasks WHERE user_id=$1 AND NOT completed)
 SELECT number,title,due_at,recurrence,count(*) OVER() FROM pending WHERE
 ($2='list' OR (due_at<$4 AND (due_at>=$3 OR $2!='tomorrow')) OR (due_at IS NULL AND $2!='tomorrow'))
 ORDER BY due_at NULLS LAST,number LIMIT 5`, p.owner, s.Control, start, start.AddDate(0, 0, 1))
		if err != nil {
			return "", err
		}
		defer rows.Close()
		var items []string
		var count int
		for rows.Next() {
			var number int
			var title, rule string
			var due *time.Time
			if err := rows.Scan(&number, &title, &due, &rule, &count); err != nil {
				return "", err
			}
			if due != nil {
				title += ". Due " + due.In(indiaTime).Format("2 January at 3:04 PM")
			}
			if rule != "" {
				title += ", repeating " + rule
			}
			items = append(items, fmt.Sprintf("Task %d. %s", number, title))
		}
		if err := rows.Err(); err != nil {
			return "", err
		}
		prefix := ""
		if s.Control == "briefing" {
			now := time.Now().In(indiaTime)
			calCtx, cancel := context.WithTimeout(ctx, 9*time.Second)
			defer cancel()
			agenda := make(chan string, 1)
			go func() { agenda <- connected.Calendar(calCtx, now) }()
			prefix = "G" + s.Text[1:] + ". " + now.Format("Monday, 2 January, 3:04 PM. ") + briefing(ctx, now) + " " + <-agenda + " "
		}
		if count == 0 {
			return prefix + "No pending tasks.", nil
		}
		if count > 5 {
			prefix += fmt.Sprintf("Showing the first five of %d pending tasks. ", count)
		}
		return prefix + strings.Join(items, ". "), nil
	}
	return "", fmt.Errorf("unknown task operation")
}
