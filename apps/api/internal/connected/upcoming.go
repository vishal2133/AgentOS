package connected

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type Meeting struct {
	ID, Title string
	Start     time.Time
	Announced bool
}
type calendarItem struct {
	ID, Summary, Status, Visibility, EventType string
	Start, End                                 struct{ DateTime, Date string }
	Location                                   string
	Attendees                                  []struct {
		Self           bool
		ResponseStatus string
	}
	ExtendedProperties struct{ Private map[string]string }
}

func (item calendarItem) skip() bool {
	if item.Status == "cancelled" {
		return true
	}
	for _, a := range item.Attendees {
		if a.Self && a.ResponseStatus == "declined" {
			return true
		}
	}
	return false
}

func (item calendarItem) upcoming(now time.Time) (Meeting, bool) {
	e, ok := item.entry(now)
	if !ok || e.AllDay || !e.Start.After(now) || e.Start.After(now.Add(10*time.Minute)) {
		return Meeting{}, false
	}
	return Meeting{ID: e.ID, Title: e.Title, Start: e.Start}, true
}

type CalendarEntry struct {
	ID, Title, Revision string
	Start, End          time.Time
	AllDay              bool
}
type CalendarWindow struct {
	Entries  []CalendarEntry
	Meetings []Meeting
	Until    time.Time
}

func (item calendarItem) entry(now time.Time) (CalendarEntry, bool) {
	if item.ID == "" || item.skip() || item.ExtendedProperties.Private["jarvisReminder"] == "1" || (item.EventType != "" && item.EventType != "default") {
		return CalendarEntry{}, false
	}

	var start, end time.Time
	all := item.Start.Date != ""
	if all {
		start, _ = time.ParseInLocation("2006-01-02", item.Start.Date, now.Location())
		end, _ = time.ParseInLocation("2006-01-02", item.End.Date, now.Location())
	} else {
		start, _ = time.Parse(time.RFC3339, item.Start.DateTime)
		end, _ = time.Parse(time.RFC3339, item.End.DateTime)
	}
	if start.IsZero() || !end.After(now) {
		return CalendarEntry{}, false
	}
	title := strings.Join(strings.Fields(item.Summary), " ")
	if title == "" || item.Visibility == "private" || item.Visibility == "confidential" || strings.Contains(strings.ToLower(title), "hey jarvis") {
		title = "A calendar event"
	}
	if len([]rune(title)) > 90 {
		title = string([]rune(title)[:90])
	}
	revision := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%q %q %q %d %d %t", item.Summary, item.Visibility, item.Location, start.Unix(), end.Unix(), all))))
	return CalendarEntry{item.ID, title, revision, start.In(now.Location()), end.In(now.Location()), all}, true
}

// Only return complete windows. Never infer removals from a partial page.
func ReadWindow(ctx context.Context, now time.Time) (CalendarWindow, error) {
	token, err := Token(ctx, "calendar")
	if err != nil {
		return CalendarWindow{}, err
	}
	window := CalendarWindow{Until: now.AddDate(0, 0, 7)}
	q := url.Values{"timeMin": {now.Format(time.RFC3339)}, "timeMax": {window.Until.Format(time.RFC3339)}, "singleEvents": {"true"}, "orderBy": {"startTime"}, "maxResults": {"250"}, "fields": {"nextPageToken,items(id,summary,start,end,location,status,visibility,eventType,attendees(self,responseStatus),extendedProperties/private)"}}
	for page := 0; page < 4; page++ {
		var list struct {
			Items         []calendarItem
			NextPageToken string
		}
		if err = request(ctx, token, "GET", calendarEvents+"?"+q.Encode(), "", &list); err != nil {
			return CalendarWindow{}, err
		}
		for _, item := range list.Items {
			if entry, ok := item.entry(now); ok {
				window.Entries = append(window.Entries, entry)
			}
			if meeting, ok := item.upcoming(now); ok {
				window.Meetings = append(window.Meetings, meeting)
			}
		}
		if list.NextPageToken == "" {
			return window, nil
		}
		q.Set("pageToken", list.NextPageToken)
	}
	return CalendarWindow{}, ErrConnect
}
