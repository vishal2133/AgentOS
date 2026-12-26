package connected

import (
	"encoding/json"
	"testing"
	"time"
)

func TestUpcoming(t *testing.T) {
	now := time.Date(2026, 12, 25, 16, 0, 0, 0, time.UTC)
	for _, v := range []struct{ fields, want string }{
		{"", "Exam"},
		{",\"visibility\":\"private\"", "A calendar event"},
		{",\"status\":\"cancelled\"", ""},
		{",\"attendees\":[{\"self\":true,\"responseStatus\":\"declined\"}]", ""},
		{",\"extendedProperties\":{\"private\":{\"jarvisReminder\":\"1\"}}", ""},
	} {
		var item calendarItem
		if err := json.Unmarshal([]byte(`{"id":"a","summary":"Exam","start":{"dateTime":"2026-12-25T16:10:00Z"},"end":{"dateTime":"2026-12-25T16:20:00Z"}`+v.fields+"}"), &item); err != nil {
			t.Fatal(err)
		}
		m, ok := item.upcoming(now)
		if ok != (v.want != "") || m.Title != v.want {
			t.Error(v)
		}
		if _, ok = item.upcoming(now.Add(-time.Second)); ok {
			t.Fatal("too early")
		}
	}
}
