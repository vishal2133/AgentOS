package main

import (
	_ "embed"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
)

var validID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var requestLog = slog.New(slog.NewJSONHandler(os.Stderr, nil))
var apiCalls, apiMicros atomic.Uint64

func measure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		route := chi.RouteContext(r.Context()).RoutePattern()
		if route == "" || w.Header().Get("Content-Type") == "text/event-stream" {
			return
		}
		elapsed := time.Since(start)
		apiMicros.Add(uint64(elapsed.Microseconds()))
		apiCalls.Add(1)
		// Never log URLs, arbitrary route parameters, authorization or bodies.
		attrs := []any{"route", route, "duration_us", elapsed.Microseconds()}
		if len(route) >= 9 && route[:9] == "/v1/runs/" {
			if id := chi.URLParam(r, "id"); validID.MatchString(id) {
				attrs = append(attrs, "run_id", id)
			}
		}
		requestLog.Info("api", attrs...)
	})
}

type providerReport struct {
	Ollama   string    `json:"ollama"`
	Fallback bool      `json:"fallback_configured"`
	Checked  time.Time `json:"checked_at"`
}

var latest atomic.Pointer[providerReport]

func reportProviders(w http.ResponseWriter, r *http.Request) {
	var report providerReport
	if !decode(w, r, &report) {
		return
	}
	switch report.Ollama {
	case "available", "missing", "offline":
	default:
		reject(w, 400)
		return
	}
	report.Checked = time.Now().UTC()
	latest.Store(&report)
	w.WriteHeader(204)
}

//go:embed metrics.sql
var metricsSQL string

func (a *authAPI) metrics(w http.ResponseWriter, r *http.Request, p principal) {
	var data json.RawMessage
	if err := a.store.QueryRow(r.Context(), metricsSQL, p.owner).Scan(&data); err != nil {
		reject(w, 503)
		return
	}
	report := latest.Load()
	if report != nil && time.Since(report.Checked) > 35*time.Second {
		report = nil
	}
	n := apiCalls.Load()
	respond(w, 200, map[string]any{"provider": report, "runs": data, "api_calls": n, "api_ms": float64(apiMicros.Load()) / float64(max(n, 1)) / 1000})
}
