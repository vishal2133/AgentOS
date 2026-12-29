package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var stalePage = errors.New("page changed")
var recentUnavailable = errors.New("recent filter unavailable")
var visualUnverified = errors.New("visual action unverified")
var resultMissing = errors.New("video result missing")
var resultAmbiguous = errors.New("video result ambiguous")
var captionsMissing = errors.New("captions unavailable")
var screenUnavailable = errors.New("screen control unavailable")
var qualityVoice = regexp.MustCompile("^(?:(?:set|change|switch|increase|lower) (?:the )?)?(?:(?:youtube |video )?quality (?:to )?|(?:switch|change) to )(auto|automatic|best|highest|lowest|4k|8k|144|240|360|480|720|1080|1440|2160|4320)(?: ?p)?$")
var captionVoice = regexp.MustCompile("^(?:(?:turn|switch) (on|off) (?:the )?|(?:turn |switch )?(?:the )?)(?:closed )?(?:captions?|subtitles?|cc)(?: (on|off))?$")
var activeSearch = regexp.MustCompile("(?i)^(?:(?:search here for|use (?:the )?search (?:box|bar|field) to search for) (.+)|(?:type|enter) (.+?) (?:in|into) (?:the )?search (?:box|bar|field) and (?:click search|submit|search))$")
var visualType = regexp.MustCompile("(?i)^(?:type|enter|write) (.+?) (?:in|into) (?:the )?(notepad|(?:google )?search (?:box|bar|field))$")
var visualButton = regexp.MustCompile("^(?:click|press|select) (?:on )?(?:the )?(new tab|search box|search field|search bar|google search|search|pause|play)(?: button)?(?: on (?:my |the )?screen)?$")
var typeSearch = regexp.MustCompile("(?i)^type (.+?) (?:in|into) (?:the )?youtube search(?: box| bar)?$")
var safeQuery = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9 ,.'?+&_-]{0,99}$")
var visibleVideo = regexp.MustCompile("(?i)^(?:play|open|click) (?:the )?(?:(?:visible|on screen) (?:video|result)(?: called| named| titled)?|one (?:called|named|titled|that says)|video on screen (?:called|named|titled)) (.+)$")
var safeTitle = regexp.MustCompile("^[\\p{L}\\p{M}\\p{N}][\\p{L}\\p{N}\\p{M} ,.'?!:+&_-]{1,149}$")
var resultVoice = regexp.MustCompile("^(?:play|open|click|select) (?:on )?(?:the )?(?:(?:video|result) (?:number )?)?(first|second|third|fourth|fifth|one|two|three|four|five|1st|2nd|3rd|4th|5th|[1-5])(?: (?:one|video|result|search result))?(?: from (?:the )?(?:search )?results)?$")
var resultRanks = map[string]string{"first": "1", "one": "1", "1st": "1", "second": "2", "two": "2", "2nd": "2", "third": "3", "three": "3", "3rd": "3", "fourth": "4", "four": "4", "4th": "4", "fifth": "5", "five": "5", "5th": "5"}
var scrollVoice = regexp.MustCompile("^scroll (?:the page )?(up|down|to the top|to the bottom)(?: please)?$")
var allowedScreen = regexp.MustCompile("^(recentweek|browserback|visibletitle|result[1-5]|scroll(?:up|down|top|bottom)|describe|closevideo|captionson|captionsoff|qualitymenu|quality(?:auto|highest|lowest|144|240|360|480|720|1080|1440|2160|4320)|typesubmit|typenote|typegoogle|typefield|focussearch|newtab|googlesearch|typesearch|clicksearch|clickpause|clickplay|fullscreen|exitfullscreen)$")

func screenStep(raw string) (desktopStep, bool) {
	phrase := spokenRequest.ReplaceAllString(strings.TrimRight(raw, ".?!"), "")
	s := strings.ToLower(phrase)
	c, text := "", ""
	switch s {
	case "find something more recent", "find something newer", "show newer videos", "show more recent videos", "show me something more recent", "show videos from this week", "filter by this week":
		c = "recentweek"
	case "go back", "back", "go back one page", "go back to the previous page", "previous page", "go to the previous page", "go back to results", "go back to the results", "go back to search results", "go back to the search results", "go back to youtube results":
		c = "browserback"
	case "what's on my screen", "whats on my screen", "what is on my screen", "describe my screen", "describe the screen", "what do you see on my screen", "read my screen", "what am i watching":
		c = "describe"
	case "close", "close it", "close the video", "close this video", "close video", "close youtube", "close the youtube video", "close the youtube tab":
		c = "closevideo"
	case "turn on subtitles", "enable subtitles", "enable captions", "enable caption", "show captions", "show subtitles":
		c = "captionson"
	case "disable subtitles", "disable captions", "disable caption", "hide captions", "hide subtitles":
		c = "captionsoff"
	case "open quality", "show video quality", "change quality", "change the quality", "open quality settings":
		c = "qualitymenu"
	case "increase quality", "increase the quality", "increase video quality", "best quality":
		c = "qualityhighest"
	case "decrease quality", "decrease the quality", "decrease video quality":
		c = "qualitylowest"
	case "click search", "click the search button", "click youtube search":
		c = "clicksearch"
	case "click pause", "click the pause button":
		c = "clickpause"
	case "click play", "click the play button":
		c = "clickplay"
	case "full screen", "fullscreen", "enter fullscreen", "enter full screen":
		c = "fullscreen"
	case "exit full screen", "exit fullscreen":
		c = "exitfullscreen"
	}
	if m := resultVoice.FindStringSubmatch(s); m != nil {
		rank := m[1]
		if n := resultRanks[rank]; n != "" {
			rank = n
		}
		c = "result" + rank
	}
	if m := scrollVoice.FindStringSubmatch(s); m != nil {
		c = "scroll" + strings.TrimPrefix(m[1], "to the ")
	}
	if m := visibleVideo.FindStringSubmatch(phrase); m != nil && safeTitle.MatchString(m[1]) {
		c, text = "visibletitle", m[1]
	}
	if m := captionVoice.FindStringSubmatch(s); m != nil && (m[1] == "") != (m[2] == "") {
		c = "captions" + m[1] + m[2]
	}
	if m := qualityVoice.FindStringSubmatch(s); m != nil {
		q := m[1]
		switch q {
		case "automatic":
			q = "auto"
		case "4k":
			q = "2160"
		case "8k":
			q = "4320"
		case "best":
			q = "highest"
		}
		c = "quality" + q
	}
	if m := activeSearch.FindStringSubmatch(phrase); m != nil {
		query := strings.TrimSpace(m[1] + m[2])
		if !safeQuery.MatchString(query) {
			return desktopStep{}, false
		}
		return desktopStep{Operation: "screen", Control: "typesubmit", Text: query, desktopAction: desktopAction{App: "Windows"}}, true
	}
	if m := typeSearch.FindStringSubmatch(phrase); m != nil && safeQuery.MatchString(m[1]) {
		c, text = "typesearch", m[1]
	}
	if m := visualButton.FindStringSubmatch(s); m != nil {
		c = map[string]string{"new tab": "newtab", "search box": "focussearch", "search field": "focussearch", "search bar": "focussearch", "search": "clicksearch", "google search": "googlesearch", "pause": "clickpause", "play": "clickplay"}[m[1]]
	}
	if m := visualType.FindStringSubmatch(phrase); m != nil && safeQuery.MatchString(m[1]) {
		c, text = "typefield", m[1]
		if strings.HasPrefix(strings.ToLower(m[2]), "google ") {
			c = "typegoogle"
		}
		if strings.EqualFold(m[2], "notepad") {
			c = "typenote"
		}
	}
	if !allowedScreen.MatchString(c) {
		return desktopStep{}, false
	}
	return desktopStep{Operation: "screen", Control: c, Text: text, desktopAction: desktopAction{App: "Windows"}}, true
}

type pageContext struct {
	owner []byte
	stamp string
	until time.Time
}

func (p *pageContext) bind(owner []byte, now time.Time) {
	if !bytes.Equal(owner, p.owner) || !now.Before(p.until) {
		*p = pageContext{owner: bytes.Clone(owner)}
	}
}

var pageStamp = regexp.MustCompile("^[vp][a-f0-9]{64}$")

func (p *pageContext) accept(out string) (string, error) {
	stamp, body, ok := strings.Cut(out, "\n")
	stamp = strings.TrimSpace(stamp)
	if !ok || (stamp != "-" && !pageStamp.MatchString(stamp)) {
		return "", screenUnavailable
	}
	p.stamp = ""
	if stamp != "-" {
		p.stamp = stamp
		p.until = time.Now().Add(2 * time.Minute)
	}
	return strings.TrimSpace(body), nil
}
func controlScreen(ctx context.Context, step desktopStep) (string, error) {
	return new(pageContext).execute(ctx, step)
}
func (p *pageContext) execute(ctx context.Context, step desktopStep) (string, error) {
	typing := step.Control == "typesubmit" || step.Control == "typegoogle" || step.Control == "typesearch" || step.Control == "typefield" || step.Control == "typenote"
	if step.Operation != "screen" || step.App != "Windows" || !allowedScreen.MatchString(step.Control) ||
		(typing && !safeQuery.MatchString(step.Text)) || (step.Control == "visibletitle" && !safeTitle.MatchString(step.Text)) || (!typing && step.Control != "visibletitle" && step.Text != "") {
		return "", screenUnavailable
	}
	script, err := filepath.Abs("../windows/screen.ps1")
	if err != nil {
		return "", screenUnavailable
	}
	bounded, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(bounded, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-File", script, step.Control)
	cmd.Stdin = strings.NewReader(base64.StdEncoding.EncodeToString([]byte(step.Text)) + "\n" + p.stamp + "\n")
	cmd.Env = desktopEnvironment()
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil || len(out) > 8192 {
		if step.Control == "recentweek" {
			return "", recentUnavailable
		}
		if err == nil {
			return "", screenUnavailable
		}
	} else {
		msg, parseErr := p.accept(string(out))
		if parseErr != nil {
			return "", parseErr
		}
		out = []byte(msg)
		switch msg {
		case "STALE":
			return "", stalePage
		case "RECENT_UNAVAILABLE":
			return "", recentUnavailable
		}
	}
	if err == nil && strings.TrimSpace(string(out)) == "NO_MATCH" {
		return "", resultMissing
	}
	if err == nil && strings.TrimSpace(string(out)) == "AMBIGUOUS" {
		return "", resultAmbiguous
	}
	if err == nil && strings.TrimSpace(string(out)) == "NO_CAPTIONS" {
		return "", captionsMissing
	}
	if err != nil || len(out) == 0 || len(out) > 8192 {
		if strings.HasPrefix(step.Control, "type") || strings.HasPrefix(step.Control, "click") || step.Control == "newtab" || step.Control == "focussearch" || step.Control == "googlesearch" {
			return "", visualUnverified
		}
		return "", screenUnavailable
	}
	return strings.TrimSpace(string(out)), nil
}
