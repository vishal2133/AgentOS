package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMusicRouting(t *testing.T) {
	for _, q := range []string{"Play songs from one of my saved playlists on YouTube", "play my playlist on Spotify"} {
		step, ok := parseStep(q)
		if !ok || step.Operation != "music" || step.Text != "" || !strings.HasSuffix(step.Control, "playlist") {
			t.Fatal(step)
		}
	}
	for command, want := range map[string]string{
		"Play my Study playlist on YouTube":            "youtube playlist:Study",
		"Play songs from my Study playlist on YouTube": "youtube playlist:Study",
		"Play my Spotify playlist called Study":        "spotify playlist:Study",
		"Spotify play Yellow":                          "spotify track:Yellow",
		"Open Spotify and play Yellow by Coldplay":     "spotify track:Yellow by Coldplay",
		"Play music on Spotify":                        "spotify track:music",
		"Play my Study playlist on Spotify":            "spotify playlist:Study",
	} {
		s, ok := parseStep(command)
		if !ok || s.Operation != "music" || s.Control+":"+s.Text != want || s.App != "Brave" {
			t.Fatal(command, s)
		}
		if _, ok := validateProposal([]string{command}); ok {
			t.Fatal("model music action")
		}
	}
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	folder := filepath.Join(dir, "AgentOS", "Jarvis")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "playlists.json"), []byte(`{"Study":"https://www.youtube.com/watch?v=abcdefghijk&list=PLabcdef&untrusted=remove","Bad":"https://example.org/watch?v=abcdefghijk&list=PLabcdef"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := savedPlaylist("Bad"); ok {
		t.Fatal("foreign host")
	}
	var action desktopAction
	g := desktopGate{launch: func(a desktopAction) error { action = a; return nil }}
	step, _ := parseStep("Play my study playlist on YouTube")
	if _, e := g.playMusic(t.Context(), step); e != nil || action.URL != "https://www.youtube.com/watch?v=abcdefghijk&list=PLabcdef&autoplay=1" {
		t.Fatal(action, e)
	}
	step, _ = parseStep("Play Yellow by Coldplay on Spotify in Chrome")
	if _, e := g.playMusic(t.Context(), step); e != nil || action.App != "Chrome" || !strings.HasPrefix(action.URL, "https://open.spotify.com/search/Yellow%20by%20Coldplay") {
		t.Fatal(action, e)
	}
}
