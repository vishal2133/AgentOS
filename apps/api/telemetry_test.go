package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProviderReport(t *testing.T) {
	previous := latest.Load()
	defer latest.Store(previous)
	token := strings.Repeat("a", 64)
	handler := withWorkers(newRouter(nil, nil), nil, token)
	for _, tc := range []struct {
		key, body string
		status    int
	}{
		{"invalid", `{"ollama":"available"}`, 401},
		{token, `{"ollama":"other"}`, 400},
		{token, `{"ollama":"available","fallback_configured":true}`, 204},
	} {
		req := httptest.NewRequest(http.MethodPost, "/internal/jobs/providers", strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tc.key)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("provider report status %d want %d", rec.Code, tc.status)
		}
	}
	if v := latest.Load(); v == nil || v.Checked.IsZero() || !v.Fallback || v.Ollama != "available" {
		t.Fatal("missing worker health")
	}
}
