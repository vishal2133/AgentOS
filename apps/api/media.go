package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var mediaUnavailable = errors.New("media command unavailable")
var systemUnavailable = errors.New("system control unavailable")
var brightnessRequest = regexp.MustCompile(`^set (?:the )?brightness (?:to )?([0-9]{1,3})(?: ?%| percent)?$`)

var relativeLevel = regexp.MustCompile("^(increase|decrease|raise|lower|turn up|turn down) (?:the )?(?:screen |system )?(brightness|volume)(?: by ([1-9][0-9]?|100)(?: ?%| percent)?)?$")

func systemStep(raw string) (desktopStep, bool) {
	s := strings.ToLower(spokenRequest.ReplaceAllString(strings.TrimRight(raw, ".?!"), ""))
	s = strings.ReplaceAll(s, "screen brightness", "brightness")
	switch s {
	case "brightness up", "turn brightness up", "turn the brightness up", "make it brighter":
		s = "increase brightness"
	case "brightness down", "turn brightness down", "turn the brightness down", "make it dimmer":
		s = "decrease brightness"
	}
	if m := relativeLevel.FindStringSubmatch(s); m != nil {
		up := m[1] == "increase" || m[1] == "raise" || m[1] == "turn up"
		op, control := "system", "dimmer"
		if up {
			control = "brighter"
		}
		if m[2] == "volume" {
			op, control = "media", "quieter"
			if up {
				control = "louder"
			}
		}
		if m[3] != "" {
			control += " " + m[3]
		}
		return desktopStep{Operation: op, Control: control, desktopAction: desktopAction{App: "Windows"}}, true
	}
	control := map[string]string{"minimize all windows": "minimize", "restore windows": "restore", "take a screenshot": "screenshot"}[s]
	if m := brightnessRequest.FindStringSubmatch(s); m != nil {
		value, _ := strconv.Atoi(m[1])
		if value < 1 || value > 100 {
			return desktopStep{}, false
		}
		control = "brightness " + strconv.Itoa(value)
	}
	if control == "" {
		return desktopStep{}, false
	}
	return desktopStep{Operation: "system", Control: control, desktopAction: desktopAction{App: "Windows"}}, true
}

var playbackRequest = regexp.MustCompile(`^(pause|resume|play|skip|next|previous|skip to next|skip to the next|go to the next|go to the previous|mute|unmute)(?: (?:a |the |this |current )?(?:youtube )?(?:video|music|song|track|playback|audio|sound|volume|youtube))?$`)
var volumeRequest = regexp.MustCompile(`^(?:set |change |turn )?(?:the |system )?volume (?:to |at )?([0-9]{1,3})(?: ?%| percent)?$`)
var mediaNames = map[string]string{
	"pause": "pause", "resume": "resume", "play": "resume", "next": "next", "skip": "next", "previous": "previous",
	"skip to next": "next", "skip to the next": "next", "go to the next": "next", "go to the previous": "previous",
	"mute": "mute", "unmute": "unmute", "volume up": "louder", "volume down": "quieter",
	"increase volume": "louder", "decrease volume": "quieter", "lower volume": "quieter", "raise volume": "louder",
	"turn up volume": "louder", "turn down volume": "quieter", "turn volume up": "louder", "turn volume down": "quieter",
	"fast forward": "forward", "skip forward": "forward", "skip forward 10 seconds": "forward", "rewind": "back", "go back 10 seconds": "back", "rewind 10 seconds": "back",
}

func mediaStep(raw string) (desktopStep, bool) {
	s := strings.ToLower(spokenRequest.ReplaceAllString(strings.TrimRight(raw, ".?!"), ""))
	s = strings.ReplaceAll(s, " the volume", " volume")
	if s == "play next video" || s == "play previous video" || s == "play the next video" || s == "play the previous video" {
		s = strings.TrimPrefix(strings.TrimPrefix(s, "play "), "the ")
	}
	if m := playbackRequest.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	control := mediaNames[s]
	if m := volumeRequest.FindStringSubmatch(s); m != nil {
		value, _ := strconv.Atoi(m[1])
		if value > 100 {
			return desktopStep{}, false
		}
		control = "volume " + strconv.Itoa(value)
	}
	if control == "" {
		return desktopStep{}, false
	}
	return desktopStep{Operation: "media", Control: control, desktopAction: desktopAction{App: "Windows"}}, true
}

var validLevel = regexp.MustCompile("^(?:(?:brighter|dimmer|quieter|louder|brightness) (?:100|[1-9][0-9]?)|volume (?:100|[1-9]?[0-9]))$")

func controlMedia(ctx context.Context, control string) (string, error) {
	args := strings.Fields(control)
	switch control {
	case "brighter", "dimmer", "pause", "resume", "next", "previous", "mute", "unmute", "louder", "quieter", "forward", "back", "minimize", "restore", "screenshot":
	default:
		if len(args) != 2 || !validLevel.MatchString(control) {
			return "", mediaUnavailable
		}
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 0 || n > 100 || (args[0] == "brightness" && n == 0) || strconv.Itoa(n) != args[1] {
			return "", mediaUnavailable
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	script, err := filepath.Abs("../windows/media.ps1")
	if err != nil {
		return "", mediaUnavailable
	}
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"),
		append([]string{"-NoLogo", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-File", script}, args...)...)
	cmd.Env = desktopEnvironment()
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if control == "screenshot" || control == "minimize" || control == "restore" || args[0] == "brightness" || args[0] == "brighter" || args[0] == "dimmer" {
			return "", systemUnavailable
		}
		return "", mediaUnavailable
	}
	if control == "screenshot" {
		return "Primary display captured in Pictures under Jarvis Screenshots.", nil
	}
	if control == "minimize" || control == "restore" || args[0] == "brightness" || args[0] == "brighter" || args[0] == "dimmer" {
		return "Windows control completed: " + control + ".", nil
	}
	return "Windows media control completed: " + control + ".", nil
}
