package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var ordinalVideo = regexp.MustCompile(`(?i)^(?:open |play )?(?:the )?(first|second|third|fourth|fifth|[1-5]) (?:youtube )?(?:result|video) (?:for|about|on) (.+)$`)
var searchAndPlay = regexp.MustCompile(`(?i)^(?:open youtube and search|search youtube|search) (?:for )?(.+?) (?:on youtube )?and (?:play|open) (?:the )?(first|second|third|fourth|fifth|[1-5]) (?:video|result)$`)
var playTopic = regexp.MustCompile(`(?i)^play (.+) on youtube$`)
var directSearch = regexp.MustCompile(`(?i)^(?:open you ?tube,? (?:and |& )?(?:play|watch)|play on you ?tube|play the first (?:video|result) for|play (?:a |the )?video (?:called|titled|about)|open (?:the )?you ?tube video(?: called| titled)?) +(.+?)(?: on youtube)?$`)
var firstSearch = regexp.MustCompile(`(?i)^(?:open you ?tube and search|search you ?tube) (?:for )?(.+?)(?:,? (?:and |then )(?:play|open) (?:it|(?:the )?(?:first|top|1st) (?:one|video|result)(?: that (?:comes|pops) up)?))$`)
var openTitle = regexp.MustCompile(`(?i)^open (.+) on you ?tube$`)
var videoTitle = regexp.MustCompile(`(?i)^(?:play|open) (?:the |a )?(?:youtube )?video (?:about |of )?(.+?)(?: on you ?tube)?$`)
var scopedTopic = regexp.MustCompile(`(?i)^(.+) (?:from|by) @([a-z0-9_][a-z0-9_.-]{1,29})$`)
var videoUnavailable = errors.New("video selection unavailable")
var channelHint = regexp.MustCompile(`(?i)(?:['’]s (?:latest |newest )?video\b|\b(?:latest|newest|most recent)\b)`)
var explicitTitle = regexp.MustCompile(`(?i)^(?:open you ?tube,? and )?(?:play|open) (?:a |the )?(?:youtube )?video (?:called|titled|named) (.+?)(?: on youtube)?$`)
var spokenRequest = regexp.MustCompile(`(?i)^(?:(?:can|could|would) you )?(?:please )?`)
var namedUpload = regexp.MustCompile(`(?i)^(?:open you ?tube,? (?:and |& ))?play (?:(?:a|an|any|the) )?(?:(?:latest|newest|most recent) )?(.+?)(?:['’]s)? (?:latest |newest )?(?:youtube )?video(?: on youtube)?$`)
var channelVideo = regexp.MustCompile(`(?i)^(?:(?:open you ?tube,? and )?play|open) (?:(?:a|any|the|one) )?(?:(latest|newest|most recent|first|second|third|fourth|fifth) )?(?:youtube )?video (?:from|by|of|on channel) (?:the )?(?:channel )?(.+?)(?: on youtube)?$`)
var channelTopic = regexp.MustCompile(`(?i)^(?:open you ?tube and )?play (?:a video (?:about|on) )?(.+?) (?:from|by) (?:the )?(?:channel )?(.+?)(?: on youtube)?$`)
var displayName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} .&'_-]{0,69}$`)
var unsupportedRank = regexp.MustCompile(`(?i)^(?:the )?(?:[0-9]+(?:st|nd|rd|th)?|sixth|seventh|eighth|ninth|tenth|last) (?:youtube )?(?:video|result)\b`)

func videoStep(s string) (desktopStep, bool) {
	s = strings.TrimSpace(spokenRequest.ReplaceAllString(strings.TrimRight(s, "?.!"), ""))
	browser, phrase := browserChoice(s)
	step := desktopStep{desktopAction: desktopAction{App: "Brave"}, Pick: 1}
	if browser == "chrome" {
		step.App = "Chrome"
	}
	var name, query string
	if match := explicitTitle.FindStringSubmatch(phrase); match != nil && !strings.Contains(match[1], "://") {
		step.URL = "https://www.youtube.com/results?search_query=" + url.QueryEscape(strings.TrimSpace(match[1]))
		return step, true
	}
	if match := firstSearch.FindStringSubmatch(phrase); match != nil && !strings.Contains(match[1], "://") {
		step.URL = "https://www.youtube.com/results?search_query=" + url.QueryEscape(strings.TrimSpace(match[1]))
		return step, true
	}
	if match := namedUpload.FindStringSubmatch(phrase); match != nil && !ordinalVideo.MatchString(phrase) && !searchAndPlay.MatchString(phrase) && !strings.Contains(strings.ToLower(match[1]), " from ") {
		candidate := strings.TrimSpace(match[1])
		switch strings.ToLower(candidate) {
		case "a", "the", "any", "next", "previous", "last", "latest", "first", "second", "third", "fourth", "fifth", "sixth", "youtube", "this", "current":
			return desktopStep{}, false
		}
		// A descriptive phrase before "video" is normally a search, not a channel.
		// Preserve explicit channel requests, possessives and latest-upload requests.
		if len(strings.Fields(candidate)) > 1 && !channelHint.MatchString(phrase) && !strings.Contains(candidate, "://") {
			step.URL = "https://www.youtube.com/results?search_query=" + url.QueryEscape(candidate)
			return step, true
		}
		phrase = "play a video from " + candidate
	}
	if m := channelVideo.FindStringSubmatch(phrase); m != nil {
		name = m[2]
		for i, rank := range []string{"second", "third", "fourth", "fifth"} {
			if strings.EqualFold(m[1], rank) {
				step.Pick = i + 2
			}
		}
	} else if m := channelTopic.FindStringSubmatch(phrase); m != nil && !unsupportedRank.MatchString(m[1]) && (strings.HasPrefix(m[2], "@") || strings.HasPrefix(strings.ToLower(phrase), "open you") || strings.Contains(strings.ToLower(phrase), " from ") || strings.Contains(strings.ToLower(phrase), " by channel ")) {
		query, name = m[1], m[2]
	}
	if name != "" {
		name = strings.TrimSpace(name)
		if strings.HasSuffix(strings.ToLower(name), " channel") {
			name = strings.TrimSpace(name[:len(name)-len(" channel")])
		}
		if strings.Contains(query, "://") {
			return desktopStep{}, false
		}
		if strings.HasPrefix(name, "@") && channelHandle.MatchString(name[1:]) {
			step.URL = "https://www.youtube.com/" + name + "/videos"
			if query != "" {
				step.URL = "https://www.youtube.com/" + name + "/search?query=" + url.QueryEscape(query)
			}
		} else if displayName.MatchString(name) {
			step.Channel, step.Topic = name, query
			step.URL = "https://www.youtube.com/results?search_query=" + url.QueryEscape(name)
		} else {
			return desktopStep{}, false
		}
		return step, true
	}
	ordinal, topic := "first", ""
	if m := searchAndPlay.FindStringSubmatch(phrase); m != nil {
		topic, ordinal = m[1], m[2]
	} else {
		if m := directSearch.FindStringSubmatch(phrase); m != nil {
			topic = m[1]
			phrase = topic
		} else if m := videoTitle.FindStringSubmatch(phrase); m != nil && !videoID.MatchString(m[1]) {
			topic = m[1]
			phrase = topic
		} else if m := openTitle.FindStringSubmatch(phrase); m != nil {
			topic = m[1]
			phrase = topic
		} else if m := playTopic.FindStringSubmatch(phrase); m != nil {
			topic = m[1]
			phrase = topic
		} else if strings.HasPrefix(strings.ToLower(phrase), "play ") && !strings.HasPrefix(strings.ToLower(phrase), "play video ") && !strings.HasPrefix(strings.ToLower(phrase), "play youtube video ") {
			topic = strings.TrimSpace(phrase[5:])
			phrase = topic
		}
		if m := ordinalVideo.FindStringSubmatch(phrase); m != nil {
			ordinal, topic = m[1], m[2]
		} else if unsupportedRank.MatchString(phrase) {
			return desktopStep{}, false
		}
	}
	topic = strings.TrimSpace(topic)
	if topic == "" || strings.Contains(topic, "://") {
		return desktopStep{}, false
	}
	for i, name := range []string{"first", "second", "third", "fourth", "fifth"} {
		if strings.EqualFold(ordinal, name) || ordinal == string(rune('1'+i)) {
			step.Pick = i + 1
		}
	}
	if m := scopedTopic.FindStringSubmatch(topic); m != nil {
		step.URL = "https://www.youtube.com/@" + m[2] + "/search?query=" + url.QueryEscape(m[1])
	} else {
		step.URL = "https://www.youtube.com/results?search_query=" + url.QueryEscape(topic)
	}
	return step, true
}

func desktopEnvironment() []string {
	var env []string
	for _, name := range []string{"SystemRoot", "WINDIR", "TEMP", "TMP", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "ProgramFiles", "ProgramFiles(x86)", "ProgramData", "HOMEDRIVE", "HOMEPATH", "USERNAME", "COMSPEC"} {
		if value := os.Getenv(name); value != "" {
			env = append(env, name+"="+value)
		}
	}
	return env
}

func resolveVideo(ctx context.Context, step desktopStep) (string, error) {
	dir, err := filepath.Abs("../web")
	if err != nil {
		return "", err
	}
	child, cancel := context.WithTimeout(ctx, 23*time.Second)
	defer cancel()
	cmd := exec.CommandContext(child, "node.exe", "youtube.mjs")
	cmd.Dir = dir
	cmd.Env = desktopEnvironment()
	cmd.WaitDelay = time.Second
	input, _ := json.Marshal(step)
	cmd.Stdin = strings.NewReader(string(input))
	raw, err := cmd.Output()
	var result struct {
		ID string `json:"id"`
	}
	if err != nil || json.Unmarshal(raw, &result) != nil || !videoID.MatchString(result.ID) {
		return "", videoUnavailable
	}
	return result.ID, nil
}
