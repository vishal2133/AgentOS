package main

import (
	"agentos.local/api/internal/connected"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var musicPlay = regexp.MustCompile(`(?i)^(?:play|listen to|put on) (.+)$`)
var musicSuffix = regexp.MustCompile(`(?i) (?:on|using|from|via|in) (spotify|you ?tube)$`)
var musicPrefix = regexp.MustCompile(`(?i)^(?:open )?(spotify|you ?tube)(?:,? and play |,? play | )(.+)$`)
var namedList = regexp.MustCompile(`(?i)^(?:my |the )?(?:saved )?playlist(?: called| named)? (.+)$`)
var listSuffix = regexp.MustCompile(`(?i)^(?:my |the )?(?:saved )?(.+) playlist$`)
var musicService = regexp.MustCompile(`(?i)^(?:my )?(spotify|you ?tube) (.+)$`)
var playlistID = regexp.MustCompile(`^[a-zA-Z0-9_-]{2,100}$`)
var playlistUnavailable = errors.New("playlist unavailable")
var songsFrom = regexp.MustCompile(`(?i)^(?:some )?(?:songs|music|tracks|videos) from (.+)$`)
var anyPlaylist = regexp.MustCompile(`(?i)^(?:one of |any of )?(?:my |a )?(?:saved )?playlists?$`)

func musicStep(raw string) (desktopStep, bool) {
	browser, s := browserChoice(spokenRequest.ReplaceAllString(strings.TrimRight(raw, ".?!"), ""))
	service, q := "", ""
	if m := musicPlay.FindStringSubmatch(s); m != nil {
		q = m[1]
	} else if m := musicPrefix.FindStringSubmatch(s); m != nil && strings.Contains(strings.ToLower(s), "play ") {
		service, q = m[1], m[2]
	} else {
		return desktopStep{}, false
	}
	if m := musicSuffix.FindStringSubmatch(q); m != nil {
		service = m[1]
		q = q[:len(q)-len(m[0])]
	}
	if m := songsFrom.FindStringSubmatch(q); m != nil && strings.Contains(strings.ToLower(m[1]), "playlist") {
		q = m[1]
	}
	if m := musicService.FindStringSubmatch(q); m != nil {
		service, q = m[1], m[2]
	}
	list := false
	if anyPlaylist.MatchString(q) {
		q = ""
		list = true
	} else if m := namedList.FindStringSubmatch(q); m != nil {
		q = m[1]
		list = true
	} else if m := listSuffix.FindStringSubmatch(q); m != nil {
		q = m[1]
		list = true
	}
	q = strings.TrimSpace(q)
	if (!list && q == "") || q == "." || q == ".." || strings.Contains(q, "://") {
		return desktopStep{}, false
	}
	step := desktopStep{Operation: "music", Text: q, Control: "youtube playlist", desktopAction: desktopAction{App: "Brave"}}
	if browser == "chrome" {
		step.App = "Chrome"
	}
	if strings.EqualFold(service, "spotify") {
		step.Control = "spotify track"
		if list {
			step.Control = "spotify playlist"
		}
	} else if !list {
		return desktopStep{}, false
	}
	return step, true
}
func playlistURL(list, video string) (string, error) {
	if !playlistID.MatchString(list) || !videoID.MatchString(video) {
		return "", playlistUnavailable
	}
	return "https://www.youtube.com/watch?v=" + video + "&list=" + list + "&autoplay=1", nil
}
func savedPlaylist(name string) (string, bool) {
	dir := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(dir) {
		return "", false
	}
	data, e := os.ReadFile(filepath.Join(dir, "AgentOS", "Jarvis", "playlists.json"))
	var aliases map[string]string
	if e != nil || json.Unmarshal(data, &aliases) != nil {
		return "", false
	}
	if name == "" {
		for key := range aliases {
			if name == "" || strings.ToLower(key) < strings.ToLower(name) {
				name = key
			}
		}
	}
	for key, raw := range aliases {
		if !strings.EqualFold(strings.TrimSpace(key), name) {
			continue
		}
		u, e := url.Parse(raw)
		if e != nil || u.Scheme != "https" || u.Host != "www.youtube.com" || u.Path != "/watch" || u.User != nil {
			return "", false
		}
		address, e := playlistURL(u.Query().Get("list"), u.Query().Get("v"))
		return address, e == nil
	}
	return "", false
}
func (g *desktopGate) playMusic(ctx context.Context, s desktopStep) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	action := s.desktopAction
	switch s.Control {
	case "youtube playlist":
		address, ok := savedPlaylist(s.Text)
		if !ok {
			list, video, e := connected.YouTube(ctx, s.Text)
			if e != nil {
				return "", playlistUnavailable
			}
			address, e = playlistURL(list, video)
			if e != nil {
				return "", e
			}
		}
		action.URL = address
	case "spotify track", "spotify playlist":
		address, started := connected.Spotify(ctx, s.Text, s.Control == "spotify playlist")
		if started {
			return "Spotify accepted playback on your active computer.", nil
		}
		action.URL = address
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "Opened Spotify in " + action.App + ". Direct playback was unavailable. Select Play there.", g.launch(action)
	default:
		return "", playlistUnavailable
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "Opened your YouTube playlist in " + action.App + ".", g.launch(action)
}
