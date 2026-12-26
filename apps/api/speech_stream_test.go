package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSpeechFrames(t *testing.T) {
	for _, tc := range []struct {
		tail string
		ok   bool
	}{
		{`{"answer":"Hello. Next."}`, true},
		{`{"answer":"Other."}`, false},
		{`{"first":"Again."}`, false},
	} {
		got := ""
		_, err := readSpeech(bufio.NewScanner(strings.NewReader("{\"first\":\"Hello.\"}\n"+tc.tail)), func(s string) error { got = s; return nil })
		if got != "Hello." || (err == nil) != tc.ok {
			t.Fatal(got, err)
		}
	}
}

func TestLocalSpeechHTTP(t *testing.T) {
	if os.Getenv("JARVIS_TEST_LOCAL_STREAM") != "1" {
		t.Skip("requires local Qwen and Windows worker")
	}
	a := authAPI{desktop: &desktopGate{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.desktopChat(w, r, principal{}) }))
	defer server.Close()
	start := time.Now()
	client := &http.Client{Timeout: 60 * time.Second}
	res, err := client.Post(server.URL+"/desktop/chat?stream=2", "application/json", strings.NewReader(`{"question":"Explain why the sky is blue in three sentences.","auto":false}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.Status)
	}
	frames := json.NewDecoder(res.Body)
	prefix := ""
	for i := 0; i <= 64; i++ {
		var frame struct{ Prefix, Answer, Provider string }
		if err := frames.Decode(&frame); err != nil {
			t.Fatal(err)
		}
		if frame.Prefix == "" {
			if i < 2 || frame.Provider != "Qwen" || !strings.HasPrefix(frame.Answer, prefix) {
				t.Fatal("missing or invalid stream")
			}
			t.Log("complete", time.Since(start))
			return
		}
		if !strings.HasPrefix(frame.Prefix, prefix) || frame.Prefix == prefix {
			t.Fatal("invalid prefix")
		}
		prefix = frame.Prefix
		t.Log("sentence", i+1, time.Since(start))
	}
	t.Fatal("missing final event")
}
