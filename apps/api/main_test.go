package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoutes(t *testing.T) {
	router := newRouter(func(context.Context) error {
		t.Fatal("unexpected database check")
		return nil
	}, nil)
	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{"GET", "/health", http.StatusOK},
		{"POST", "/health", http.StatusMethodNotAllowed},
		{"GET", "/unknown", http.StatusNotFound},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d", rec.Code, tc.want)
			}
			if tc.want == http.StatusOK {
				if got := rec.Header().Get("Content-Type"); got != "application/json" {
					t.Errorf("unexpected content type %q", got)
				}
				if got := rec.Body.String(); got != `{"status":"ok"}` {
					t.Errorf("unexpected body %q", got)
				}
			}
		})
	}
}

func TestReadiness(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
		body string
	}{
		{nil, 200, `{"status":"ready"}`},
		{context.DeadlineExceeded, 503, `{"status":"unavailable"}`},
	} {
		router := newRouter(func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("missing readiness deadline")
			}
			return tc.err
		}, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", "/ready", nil))
		if rec.Code != tc.code || rec.Body.String() != tc.body {
			t.Errorf("got %d %s", rec.Code, rec.Body.String())
		}
	}
}
