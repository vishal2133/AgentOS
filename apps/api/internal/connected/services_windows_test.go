package connected

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

type fake func(*http.Request) (*http.Response, error)

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestConnections(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	for service := range services {
		f, address, e := Begin(service, "test", "")
		u, _ := url.Parse(address)
		if e != nil || !f.Valid(u.Query().Get("state")) || f.Valid("invalid") || u.Query().Get("code_challenge_method") != "S256" {
			t.Fatal(service)
		}
		if e = save(service, credential{ID: "test", Refresh: "test-refresh-private"}); e != nil {
			t.Fatal(e)
		}
		file, _ := path(service)
		raw, _ := os.ReadFile(file)
		if strings.Contains(string(raw), "test-refresh-private") {
			t.Fatal("plain credential")
		}
	}
	previous := client
	defer func() { client = previous }()
	active := true
	plays := 0
	client = &http.Client{Transport: fake(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/api/token", "/token":
			body = `{"access_token":"fake"}`
		case "/calendar/v3/calendars/primary/events":
			if r.Method == "POST" {
				raw, _ := io.ReadAll(r.Body)
				if strings.Contains(string(raw), "RRULE") && !strings.Contains(string(raw), "RRULE:FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR") {
					t.Fatal("wrong rule")
				}
				for _, value := range []string{"Asia/Kolkata", "jarvisReminder", "Study", "2027-01-11T08:00:00+05:30", "2027-01-11T08:10:00+05:30", `"minutes":0`} {
					if !strings.Contains(string(raw), value) {
						t.Fatal(value)
					}
				}
				break
			}
			if r.URL.Query().Get("timeMax") == "" || r.URL.Query().Get("orderBy") != "startTime" {
				t.Fatal("calendar range")
			}
			body = `{"items":[{"summary":"Exam","start":{"date":"2027-01-11"}},{"summary":"Sensitive","visibility":"private","start":{"dateTime":"2027-01-11T12:00:00+05:30"}}]}`
		case "/calendar/v3/calendars/primary/events/0123456789abcdef0123456789abcdef":
			if r.Method != "DELETE" {
				t.Fatal("expected deletion")
			}
		case "/youtube/v3/playlists":
			body = `{"items":[{"id":"PLstudy","snippet":{"title":"Study"}}]}`
		case "/youtube/v3/playlistItems":
			body = `{"items":[{"snippet":{"resourceId":{"videoId":"abcdefghijk"}}}]}`
		case "/v1/me/playlists":
			body = `{"items":[{"id":"1234567890123456789012","name":"Study"}]}`
		case "/v1/search":
			body = `{"tracks":{"items":[{"id":"1234567890123456789012"}]}}`
		case "/v1/me/player/devices":
			body = `{"devices":[]}`
			if active {
				body = `{"devices":[{"type":"Computer","is_active":true,"id":"desktop"}]}`
			}
		case "/v1/me/player/play":
			raw, _ := io.ReadAll(r.Body)
			if r.Method != "PUT" || r.URL.Query().Get("device_id") != "desktop" || !strings.Contains(string(raw), "spotify:playlist:") {
				t.Fatal("wrong playback")
			}
			plays++
		default:
			t.Fatal("unexpected endpoint", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	now := time.Date(2027, 1, 11, 8, 0, 0, 0, time.FixedZone("IST", 19800))
	if err := ScheduledReminder(t.Context(), "0123456789abcdef0123456789abcdef", "Study", now, false, "weekdays"); err != nil {
		t.Fatal(err)
	}
	for _, done := range []bool{false, true} {
		if err := Reminder(t.Context(), "0123456789abcdef0123456789abcdef", "Study", now, done); err != nil {
			t.Fatal(err)
		}
	}
	if got := Calendar(t.Context(), now); !strings.Contains(got, "Exam") || strings.Contains(got, "Sensitive") || !strings.Contains(got, "12:00 PM") {
		t.Fatal(got)
	}
	if id, v, e := YouTube(t.Context(), "Study"); e != nil || id != "PLstudy" || v != "abcdefghijk" {
		t.Fatal(id, v, e)
	}
	if _, ok := Spotify(t.Context(), "Study", true); !ok || plays != 1 {
		t.Fatal("playlist failed")
	}
	active = false
	if dest, ok := Spotify(t.Context(), "Yellow", false); ok || !strings.Contains(dest, "/track/") || plays != 1 {
		t.Fatal(dest)
	}
}
