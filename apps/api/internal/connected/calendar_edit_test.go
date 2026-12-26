package connected

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCalendarEdit(t *testing.T) {
	prior := client
	defer func() { client = prior }()
	now := time.Now().UTC().Truncate(time.Minute)
	start := now.Add(24 * time.Hour)
	item := candidate{ID: "event_1", Etag: "rev1", Summary: "Test", EventType: "default"}
	item.Start.DateTime = start
	item.End.DateTime = start.Add(45 * time.Minute)
	item.Organizer.Self = true
	items := []candidate{item}
	writes := 0
	status := 200
	client = &http.Client{Transport: syncTransport(func(r *http.Request) (*http.Response, error) {
		body := "{}"
		if r.Method == "GET" {
			data, _ := json.Marshal(map[string]any{"items": items})
			body = string(data)
		} else {
			writes++
			if r.Method != "POST" && (r.Header.Get("If-Match") != "rev1" || !strings.HasSuffix(r.URL.Path, "/event_1")) {
				t.Fatal("missing condition")
			}
			if r.Method != "DELETE" {
				data, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(data), "Asia/Kolkata") || strings.Contains(string(data), "jarvisReminder") {
					t.Fatal("incorrect payload")
				}
				if (r.Method == "POST") != strings.Contains(string(data), "summary") {
					t.Fatal("summary overwrite")
				}
			}
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	c := CalendarEdit{Action: "move", Title: "test", Start: start.Add(time.Hour)}
	find := func() string { return findEdit(t.Context(), "token", &c, now, now.AddDate(0, 0, 7), false) }
	items = append(items, item)
	if find() == "" {
		t.Fatal("ambiguous match")
	}
	items = items[:1]
	if msg := find(); msg != "" || writes != 0 || c.End.Sub(c.Start) != 45*time.Minute {
		t.Fatal("lookup", msg)
	}
	for _, action := range []string{"move", "cancel", "create"} {
		c.Action = action
		if err := c.apply(t.Context(), "token"); err != nil {
			t.Fatal(action, err)
		}
	}
	status = 412
	c.Action = "cancel"
	if c.apply(t.Context(), "token") != ErrChanged || writes != 4 {
		t.Fatal("conflict handling")
	}
}
