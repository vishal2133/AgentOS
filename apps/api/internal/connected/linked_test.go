package connected

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type syncTransport func(*http.Request) (*http.Response, error)

func (f syncTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestReadLinked(t *testing.T) {
	prior := client
	defer func() { client = prior }()
	const id = "0123456789abcdef0123456789abcdef"
	status := 200
	body := `{"id":"` + id + `","summary":"New title","start":{"dateTime":"2026-12-25T16:00:00Z"}}`
	client = &http.Client{Transport: syncTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" {
			t.Fatal("unexpected write")
		}
		content := body
		if strings.HasSuffix(r.URL.Path, "/instances") {
			content = `{"items":[{"status":"cancelled"},{"summary":"Moved","start":{"dateTime":"2026-12-26T17:00:00Z"}}]}`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(content))}, nil
	})}
	now := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)
	read := func(series bool) (LinkedReminder, error) {
		return ReadLinked(t.Context(), "test", id, series, now, now, nil)
	}
	if v, e := read(false); e != nil || v.Title != "New title" || v.Due.Hour() != 16 {
		t.Fatal(v, e)
	}
	if v, e := read(true); e != nil || v.Title != "Moved" || v.Due.Hour() != 17 {
		t.Fatal(v, e)
	}
	for _, status = range []int{403, 404, 500} {
		if v, e := read(false); e == nil || v.Cancelled {
			t.Fatal("unsafe cancellation")
		}
	}
	status = 410
	if v, e := read(false); e != nil || !v.Cancelled {
		t.Fatal("gone")
	}
	status = 200
	body = `{"id":"` + id + `","status":"cancelled"}`
	if v, e := read(false); e != nil || !v.Cancelled {
		t.Fatal("cancelled")
	}
}
