package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func verifyEvents(t *testing.T, h http.Handler, url, key string) {
	t.Helper()
	check := func(query string, offset int, want string) {
		t.Helper()
		rec := runRequest(h, "GET", url+"/events"+query, key, "", "")
		var page struct {
			Events []struct {
				Sequence, Attempt int
				Kind              string
				Step              *int
				CreatedAt         string `json:"created_at"`
			}
			Next int `json:"next_after"`
		}
		decoder := json.NewDecoder(rec.Body)
		decoder.DisallowUnknownFields()
		if rec.Code != 200 || decoder.Decode(&page) != nil || page.Events == nil || page.Next != offset+len(page.Events) {
			t.Fatal("invalid event metadata or cursor")
		}
		var kinds []string
		for i, event := range page.Events {
			if event.Sequence != offset+i+1 || event.CreatedAt == "" {
				t.Fatal("event gap")
			}
			if event.Kind == "tool_result" && (event.Step == nil || *event.Step != 3 || event.Attempt != 1) {
				t.Fatal("incorrect tool correlation")
			}
			if event.Kind == "completed" && event.Attempt != 3 {
				t.Fatal("incorrect final attempt")
			}
			kinds = append(kinds, event.Kind)
		}
		if strings.Join(kinds, " ") != want {
			t.Fatalf("unexpected event order %v", kinds)
		}
	}
	check("", 0, "queued running model_started tools tool_result retry_wait running model_started final retry_wait running completed")
	check("?after=9", 9, "retry_wait running completed")
	check("?after=12", 12, "")
}
