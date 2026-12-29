package main

import (
	"context"
	"testing"
)

func TestVoiceControls(t *testing.T) {
	for phrase, want := range map[string]string{
		"go back": "browserback", "previous page": "browserback", "go back to the search results": "browserback",
		"go back 10 seconds": "back", "play visible video the rarest answer": "visibletitle",
		"play second": "result2", "Play the third one.": "result3", "open the fourth video": "result4",
		"click result number 5": "result5", "play 2nd": "result2", "select first": "result1",
		"scroll down": "scrolldown", "scroll up": "scrollup", "scroll to the top": "scrolltop", "scroll to the bottom": "scrollbottom",
		"play visible video weirdest place": "visibletitle", "play the one called Rare Answer": "visibletitle",
		"pause a video": "pause", "resume the video": "resume", "close": "closevideo", "close it": "closevideo",
		"hey Jarvis, turn on caption": "captionson", "turn subtitles off": "captionsoff", "enable captions": "captionson",
		"set the video quality to 1080p": "quality1080", "change quality to 720 p": "quality720", "switch to 4k": "quality2160",
		"set quality to auto": "qualityauto", "increase the quality": "qualityhighest",
		"what's on my screen?": "analyze", "Click on the new tab button": "newtab", "type Hello in Notepad": "typenote", "enter dogs into the search box": "typefield", "click the search bar": "focussearch", "press google search": "googlesearch", "type trees in the Google search box": "typegoogle", "click search": "clicksearch", "type Ludwig in YouTube search": "typesearch",
		"click the pause button": "clickpause", "enter full screen": "fullscreen",
		"increase the brightness": "brighter", "decrease screen brightness by 10 percent": "dimmer 10",
		"raise the volume by 5%": "louder 5", "lower volume by 10": "quieter 10", "brightness up": "brighter",
		"set screen brightness to 50%": "brightness 50",
	} {
		steps, ok := parsePlan(phrase)
		if !ok || len(steps) != 1 || steps[0].Control != want {
			t.Errorf("%s %#v", phrase, steps)
			continue
		}
		if _, ok := validateProposal([]string{phrase}); ok {
			t.Errorf("accepted model action %s", phrase)
		}
		if want == "typesearch" && steps[0].Text != "Ludwig" {
			t.Fatal("lost query")
		}
	}
}
func TestRestrictedScreen(t *testing.T) {
	for _, bad := range []string{"scroll down then close it", "click the third one then open chrome", "close everything", "click buy", "click the send button", "type text in the password field", "type hello in Notepad then click search", "type a;cmd into the search box", "type hello into terminal", "click at 50 20", "type hi;cmd into youtube search", "turn on captions off", "set quality to 9999p", "close it then open chrome", "increase brightness by 101", "increase volume by 0"} {
		if _, ok := parsePlan(bad); ok {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, bad := range []desktopStep{{Operation: "screen", Control: "anything"}, {Operation: "screen", Control: "typenote", Text: "text\nmore"}, {Operation: "screen", Control: "newtab", Text: "extra"}, {Operation: "screen", Control: "typesearch", Text: "a\nb"}, {Operation: "screen", Control: "describe", Text: "extra"}} {
		bad.App = "Windows"
		if _, err := controlScreen(t.Context(), bad); err == nil {
			t.Error("bad request")
		}
	}
	steps, _ := parsePlan("click pause")
	gate := desktopGate{}
	if result := gate.execute(t.Context(), steps, func(context.Context, string, int) error { return screenUnavailable }); len(result) != 1 || result[0].Status != "blocked" {
		t.Fatal(result)
	}
}
