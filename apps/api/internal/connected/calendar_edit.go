package connected

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var ErrChanged = errors.New("calendar event changed")
var safeEventID = regexp.MustCompile("^[A-Za-z0-9_-]{1,1000}$")

// CalendarEdit stays on the server for the lifetime of a preview ticket.
type CalendarEdit struct {
	Action, Title   string
	Start, End      time.Time
	id, etag        string
	Original        time.Time
	Guests, SameDay bool
}

type candidate struct {
	ID, Etag, Summary, Status, EventType string
	Start, End                           struct{ DateTime time.Time }
	Organizer                            struct{ Self bool }
	Attendees                            []struct{ Self bool }
	ExtendedProperties                   struct{ Private map[string]string }
}

func FindEdit(ctx context.Context, change *CalendarEdit, from, to time.Time, exactTime bool) string {
	token, err := Token(ctx, "calendarwrite")
	if err != nil {
		return "Calendar write access is unavailable. Check CalendarWrite."
	}
	return findEdit(ctx, token, change, from, to, exactTime)
}
func findEdit(ctx context.Context, token string, change *CalendarEdit, from, to time.Time, exactTime bool) string {
	q := url.Values{"timeMin": {from.Format(time.RFC3339)}, "timeMax": {to.Format(time.RFC3339)}, "singleEvents": {"true"}, "maxResults": {"250"}, "fields": {"nextPageToken,items(id,etag,summary,status,eventType,start,end,organizer(self),attendees(self),extendedProperties/private)"}}
	var match *candidate
	for page := 0; page < 4; page++ {
		var list struct {
			NextPageToken string
			Items         []candidate
		}
		if request(ctx, token, "GET", calendarEvents+"?"+q.Encode(), "", &list) != nil {
			return "Calendar lookup failed. No change made."
		}
		for i := range list.Items {
			item := &list.Items[i]
			if item.Status == "cancelled" || item.Start.DateTime.Before(from) || !item.Start.DateTime.Before(to) || !(exactTime && change.Title == "") && !strings.EqualFold(strings.Join(strings.Fields(item.Summary), " "), change.Title) {
				continue
			}
			if exactTime && !item.Start.DateTime.Equal(from) {
				continue
			}
			if match != nil {
				return "More than one event matches. Include its original day and start time."
			}
			match = item
		}
		if list.NextPageToken == "" {
			break
		}
		if page == 3 {
			return "Too many events. Include the original day."
		}
		q.Set("pageToken", list.NextPageToken)
	}
	if match == nil {
		return "No matching upcoming timed event. Check the title and original date."
	}
	if change.Title == "" {
		change.Title = "the event at that time"
	}
	if match.ExtendedProperties.Private["jarvisReminder"] == "1" {
		return "That is a Jarvis reminder. Use its task number or edit it in Google Calendar."
	}
	if !match.Organizer.Self || (match.EventType != "" && match.EventType != "default") || !safeEventID.MatchString(match.ID) || match.Etag == "" {
		return "I can only edit regular meetings you organize."
	}
	for _, guest := range match.Attendees {
		if !guest.Self {
			change.Guests = true
		}
	}
	change.id = match.ID
	change.etag = match.Etag
	change.Original = match.Start.DateTime.In(from.Location())
	if change.Action == "move" {
		if change.SameDay {
			d := change.Original
			change.Start = time.Date(d.Year(), d.Month(), d.Day(), change.Start.Hour(), change.Start.Minute(), 0, 0, d.Location())
		}
		if !change.Start.After(time.Now()) {
			return "Choose a future start time."
		}
		duration := match.End.DateTime.Sub(match.Start.DateTime)
		if duration <= 0 || duration > 24*time.Hour {
			return "Check the event duration in Google Calendar."
		}
		change.End = change.Start.Add(duration)
	}
	return ""
}

func (c CalendarEdit) Apply(ctx context.Context) error {
	token, err := Token(ctx, "calendarwrite")
	if err != nil {
		return err
	}
	return c.apply(ctx, token)
}
func (c CalendarEdit) apply(ctx context.Context, token string) error {
	address := calendarEvents
	method := "POST"
	payload := map[string]any{}
	switch c.Action {
	case "create":
		if c.Title == "" {
			return ErrConnect
		}
		payload["summary"] = c.Title
		payload["reminders"] = map[string]bool{"useDefault": true}
	case "move", "cancel":
		if !safeEventID.MatchString(c.id) || c.etag == "" || !c.Original.After(time.Now()) {
			return ErrChanged
		}
		address += "/" + c.id
		method = "PATCH"
		if c.Action == "cancel" {
			method = "DELETE"
		}
	default:
		return ErrConnect
	}
	body := ""
	if method != "DELETE" {
		if !c.Start.After(time.Now()) || !c.End.After(c.Start) || c.End.Sub(c.Start) > 24*time.Hour {
			return ErrChanged
		}
		for key, value := range map[string]time.Time{"start": c.Start, "end": c.End} {
			payload[key] = map[string]string{"dateTime": value.Format(time.RFC3339), "timeZone": "Asia/Kolkata"}
		}
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = string(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, address+"?sendUpdates=all", strings.NewReader(body))
	if err != nil {
		return ErrConnect
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != "POST" {
		req.Header.Set("If-Match", c.etag)
	}
	res, err := client.Do(req)
	if err != nil {
		return ErrConnect
	}
	defer res.Body.Close()
	if res.StatusCode == 412 || res.StatusCode == 404 || res.StatusCode == 410 {
		return ErrChanged
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return ErrConnect
	}
	return nil
}
