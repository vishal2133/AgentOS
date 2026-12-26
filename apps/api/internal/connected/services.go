package connected

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

func request(ctx context.Context, token, method, address, body string, out any) error {
	req, e := http.NewRequestWithContext(ctx, method, address, strings.NewReader(body))
	if e != nil {
		return ErrConnect
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := client.Do(req)
	if e != nil {
		return ErrConnect
	}
	defer res.Body.Close()
	// A retry after a lost response can encounter the same server-generated
	// event ID. A deleted event can likewise already be gone.
	if method == "POST" && address == calendarEvents && res.StatusCode == http.StatusConflict {
		return nil
	}
	if method == "DELETE" && strings.HasPrefix(address, calendarEvents+"/") && (res.StatusCode == http.StatusGone || res.StatusCode == http.StatusNotFound) {
		return nil
	}
	if method == "GET" && res.StatusCode == http.StatusGone && strings.HasPrefix(address, calendarEvents+"/") {
		return errGone
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return ErrConnect
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out)
}

type event = calendarItem

func agenda(items []event, now time.Time) string {
	var lines []string
	for _, item := range items {
		if item.skip() {
			continue
		}
		label := "All day"
		if item.Start.DateTime != "" {
			start, e := time.Parse(time.RFC3339, item.Start.DateTime)
			if e != nil {
				continue
			}
			label = start.In(now.Location()).Format("3:04 PM")
			if start.Before(now) {
				label = "In progress"
			}
		}
		title := strings.Join(strings.Fields(item.Summary), " ")
		if title == "" || item.Visibility == "private" || item.Visibility == "confidential" || strings.Contains(strings.ToLower(title), "hey jarvis") {
			title = "Busy"
		}
		if len([]rune(title)) > 90 {
			title = string([]rune(title)[:90])
		}
		lines = append(lines, label+", "+title)
		if len(lines) == 4 {
			break
		}
	}
	if len(lines) == 0 {
		return "No more calendar events today."
	}
	return "On your calendar. " + strings.Join(lines, ". ") + "."
}
func Calendar(ctx context.Context, now time.Time) string {
	token, e := Token(ctx, "calendar")
	if errors.Is(e, os.ErrNotExist) {
		return ""
	}
	if e != nil {
		return "Calendar unavailable."
	}
	end := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	q := url.Values{"timeMin": {now.Format(time.RFC3339)}, "timeMax": {end.Format(time.RFC3339)}, "singleEvents": {"true"}, "orderBy": {"startTime"}, "maxResults": {"12"}, "fields": {"items(summary,status,start,visibility,attendees(self,responseStatus))"}}
	var list struct{ Items []event }
	if request(ctx, token, "GET", "https://www.googleapis.com/calendar/v3/calendars/primary/events?"+q.Encode(), "", &list) != nil {
		return "Calendar unavailable."
	}
	return agenda(list.Items, now)
}

type item struct {
	ID, Name string
	Snippet  struct {
		Title      string
		ResourceID struct{ VideoID string }
	}
}
type listing struct {
	Items               []item
	NextPageToken, Next string
}

var spotifyID = regexp.MustCompile("^[A-Za-z0-9]{22}$")
var listID = regexp.MustCompile("^[a-zA-Z0-9_-]{2,100}$")

func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func playlist(ctx context.Context, token, name string, spotify bool) (string, error) {
	next := ""
	found := ""
	for page := 0; page < 5; page++ {
		address := "https://www.googleapis.com/youtube/v3/playlists?part=snippet&mine=true&maxResults=50"
		if next != "" {
			address += "&pageToken=" + url.QueryEscape(next)
		}
		if spotify {
			address = fmt.Sprintf("https://api.spotify.com/v1/me/playlists?limit=50&offset=%d", 50*page)
		}
		var list listing
		if request(ctx, token, "GET", address, "", &list) != nil {
			return "", ErrConnect
		}
		for _, entry := range list.Items {
			title := entry.Snippet.Title
			if spotify {
				title = entry.Name
			}
			if name == "" && listID.MatchString(entry.ID) {
				return entry.ID, nil
			}
			if norm(title) == norm(name) {
				if found != "" && entry.ID != found {
					return "", ErrConnect
				}
				found = entry.ID
			}
		}
		next = list.NextPageToken
		if spotify {
			next = list.Next
		}
		if next == "" {
			break
		}
	}
	if found == "" || !listID.MatchString(found) {
		return "", ErrConnect
	}
	return found, nil
}
func YouTube(ctx context.Context, name string) (string, string, error) {
	token, e := Token(ctx, "youtube")
	if e != nil {
		return "", "", ErrConnect
	}
	id, e := playlist(ctx, token, name, false)
	if e != nil {
		return "", "", e
	}
	var videos listing
	if request(ctx, token, "GET", "https://www.googleapis.com/youtube/v3/playlistItems?part=snippet&maxResults=10&playlistId="+id, "", &videos) != nil {
		return "", "", ErrConnect
	}
	for _, v := range videos.Items {
		if v.Snippet.Title != "Deleted video" && v.Snippet.Title != "Private video" && v.Snippet.ResourceID.VideoID != "" {
			return id, v.Snippet.ResourceID.VideoID, nil
		}
	}
	return "", "", ErrConnect
}
func Spotify(ctx context.Context, query string, isPlaylist bool) (address string, started bool) {
	search := "https://open.spotify.com/search/" + url.PathEscape(query)
	if isPlaylist && query == "" {
		search = "https://open.spotify.com/collection/playlists"
	}
	resume := !isPlaylist && (norm(query) == "music" || norm(query) == "some music" || norm(query) == "my music")
	if resume {
		search = "https://open.spotify.com/"
	}
	token, e := Token(ctx, "spotify")
	if e != nil {
		return search, false
	}
	kind, id := "track", ""
	if resume {
		address = search
	} else if isPlaylist {
		kind = "playlist"
		id, e = playlist(ctx, token, query, true)
	} else {
		var reply struct{ Tracks listing }
		e = request(ctx, token, "GET", "https://api.spotify.com/v1/search?type=track&limit=1&q="+url.QueryEscape(query), "", &reply)
		if len(reply.Tracks.Items) > 0 {
			id = reply.Tracks.Items[0].ID
		}
	}
	if e != nil || (!resume && !spotifyID.MatchString(id)) {
		return search, false
	}
	if !resume {
		address = "https://open.spotify.com/" + kind + "/" + id
	}
	var devices struct {
		Devices []struct {
			ID, Type   string
			Active     bool `json:"is_active"`
			Restricted bool `json:"is_restricted"`
		}
	}
	if request(ctx, token, "GET", "https://api.spotify.com/v1/me/player/devices", "", &devices) != nil {
		return address, false
	}
	target := ""
	for _, device := range devices.Devices {
		if device.Type == "Computer" && device.Active && !device.Restricted {
			target = device.ID
			break
		}
	}
	if target == "" {
		return address, false
	}
	payload := map[string]any{"uris": []string{"spotify:track:" + id}}
	if isPlaylist {
		payload = map[string]any{"context_uri": "spotify:playlist:" + id}
	}
	raw, _ := json.Marshal(payload)
	if resume {
		raw = nil
	}
	e = request(ctx, token, "PUT", "https://api.spotify.com/v1/me/player/play?device_id="+url.QueryEscape(target), string(raw), nil)
	return address, e == nil
}
