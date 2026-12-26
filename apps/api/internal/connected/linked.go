package connected

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

var errGone = errors.New("calendar event gone")

type LinkedReminder struct {
	Title     string
	Due       time.Time
	Cancelled bool
}

// The caller supplies only IDs already linked to this user's synced tasks.
// An unreadable calendar or ambiguous 404 never authorizes task cancellation.
func ReadLinked(ctx context.Context, token, id string, series bool, now, due time.Time, last *time.Time) (LinkedReminder, error) {
	if !eventID.MatchString(id) {
		return LinkedReminder{}, ErrConnect
	}
	address := calendarEvents + "/" + id
	var item calendarItem
	err := request(ctx, token, "GET", address+"?fields=id,status,summary,start", "", &item)
	if errors.Is(err, errGone) {
		return LinkedReminder{Cancelled: true}, nil
	}
	if err != nil || item.ID != id {
		return LinkedReminder{}, ErrConnect
	}
	if item.Status == "cancelled" {
		return LinkedReminder{Cancelled: true}, nil
	}
	if series {
		from := now
		if due.Before(now) {
			from = due
		}
		if last != nil && last.Before(from) {
			from = *last
		}
		q := url.Values{"timeMin": {from.Add(-time.Second).Format(time.RFC3339)}, "maxResults": {"50"}, "fields": {"items(id,status,summary,start),nextPageToken"}}
		var list struct {
			Items         []calendarItem
			NextPageToken string
		}
		if request(ctx, token, "GET", address+"/instances?"+q.Encode(), "", &list) != nil {
			return LinkedReminder{}, ErrConnect
		}
		var first time.Time
		for _, candidate := range list.Items {
			start, e := time.Parse(time.RFC3339, candidate.Start.DateTime)
			if candidate.Status == "cancelled" || e != nil || (last != nil && !start.After(*last)) || (!first.IsZero() && !start.Before(first)) {
				continue
			}
			first = start
			item = candidate
		}
		if first.IsZero() {
			return LinkedReminder{}, ErrConnect
		}
	}
	start, err := time.Parse(time.RFC3339, item.Start.DateTime)
	if err != nil {
		return LinkedReminder{}, ErrConnect
	}
	title := strings.Join(strings.Fields(item.Summary), " ")
	if title == "" || strings.Contains(strings.ToLower(title), "hey jarvis") {
		title = "Calendar reminder"
	}
	if len([]rune(title)) > 140 {
		title = string([]rune(title)[:140])
	}
	return LinkedReminder{Title: title, Due: start}, nil
}
