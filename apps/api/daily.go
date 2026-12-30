package main

import (
	"net/url"
	"regexp"
	"strings"
)

var dailySites = map[string]string{
	"amazon":        "https://www.amazon.in/",
	"flipkart":      "https://www.flipkart.com/",
	"google sheets": "https://docs.google.com/spreadsheets/",
	"google maps":   "https://www.google.com/maps/",
	"google travel": "https://www.google.com/travel/",
	"youtube music": "https://music.youtube.com/",
	"workouts":      "https://www.youtube.com/results?search_query=home+workout",

	"chess":           "https://www.chess.com/play",
	"netmirror":       "https://net11.cc/home",
	"anime":           "https://hianime.lu/homepage",
	"spotify":         "https://open.spotify.com/",
	"my playlists":    "https://open.spotify.com/collection/playlists",
	"news":            "https://news.google.com/",
	"weather":         "https://www.google.com/search?q=weather",
	"github":          "https://github.com/vishal2133",
	"stack overflow":  "https://stackoverflow.com/",
	"leetcode":        "https://leetcode.com/",
	"gmail":           "https://mail.google.com/mail/u/0/#inbox",
	"google calendar": "https://calendar.google.com/",
	"google drive":    "https://drive.google.com/",
	"chatgpt":         "https://chatgpt.com/",
	"python docs":     "https://docs.python.org/3/",
	"go docs":         "https://pkg.go.dev/",
	"docker docs":     "https://docs.docker.com/",
	"postgresql docs": "https://www.postgresql.org/docs/",
}
var animeRequest = regexp.MustCompile(`(?i)^(?:let['‘’]?s |i want to )?watch (?:some )?anime( in (?:chrome|brave))?[.!?]?$`)

var dailySearch = map[string]string{
	"github":         "https://github.com/search?type=repositories&q=",
	"stack overflow": "https://stackoverflow.com/search?q=",
	"leetcode":       "https://leetcode.com/problemset/?search=",
	"python docs":    "https://docs.python.org/3/search.html?q=",
	"go docs":        "https://pkg.go.dev/search?q=",
}
var resourceSearch = regexp.MustCompile(`(?i)^search (github|git hub|stack ?overflow|leet ?code|python docs|go docs) for (.+)$`)
var resourceSuffix = regexp.MustCompile(`(?i)^(?:search for|look up|find) (.+) on (github|git hub|stack ?overflow|leet ?code|python docs|go docs)$`)

func dailySite(s string) string {
	switch strings.ToLower(s) {
	case "chess.com", "chess dot com", "my chess":
		return "chess"
	case "net mirror":
		return "netmirror"
	case "git hub", "my git hub", "my github":
		return "github"
	case "stackoverflow":
		return "stack overflow"
	case "leet code", "leeetcode", "my leetcode", "my leeetcode", "my leet code":
		return "leetcode"
	case "chat gpt":
		return "chatgpt"
	case "calendar", "my calendar":
		return "google calendar"
	case "drive", "my drive":
		return "google drive"
	case "mail", "mails", "my mail", "my mails", "my gmail", "email", "emails", "my emails", "my email", "my inbox":
		return "gmail"
	default:
		return strings.ToLower(s)
	}
}

func dailyDestination(s string) string {
	if m := spotifyQuery.FindStringSubmatch(s); m != nil && strings.Trim(m[1], ". ") != "" {
		return "https://open.spotify.com/search/" + url.PathEscape(m[1])
	}
	if strings.HasPrefix(strings.ToLower(s), "open ") {
		return dailySites[dailySite(s[5:])]
	}
	var site, query string
	if m := resourceSearch.FindStringSubmatch(s); m != nil {
		site, query = m[1], m[2]
	} else if m := resourceSuffix.FindStringSubmatch(s); m != nil {
		site, query = m[2], m[1]
	}
	prefix := dailySearch[dailySite(site)]
	if prefix == "" || strings.TrimSpace(query) == "" {
		return ""
	}
	return prefix + url.QueryEscape(strings.TrimSpace(query))
}

var spotifyQuery = regexp.MustCompile(`(?i)^(?:search spotify for|find on spotify) (.+)$`)
