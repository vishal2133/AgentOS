package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"agentos.local/api/internal/db"
	"agentos.local/api/internal/demo"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testDashboard(t *testing.T, ctx context.Context, pool *pgxpool.Pool, key string, owner pgtype.UUID) {
	router := newRouter(nil, pool)
	const url = "/v1/dashboard"
	if runRequest(router, "GET", url, key, "", "").Code != 403 {
		t.Fatal("application key accepted")
	}
	var other pgtype.UUID
	var runID string
	if err := pool.QueryRow(ctx, "SELECT id::text FROM agent_runs WHERE user_id=$1 LIMIT 1", owner).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/v1/metrics", "/v1/dashboard/stream"} {
		if runRequest(router, "GET", path, key, "", "").Code != 403 {
			t.Fatal("operator scope required")
		}
	}
	if err := pool.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES('dashboard@example.invalid','disabled') RETURNING id").Scan(&other); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[pgtype.UUID]int{owner: 1, other: 0} {
		token := secret("aos_s_")
		if _, err := db.New(pool).StartSession(ctx, db.StartSessionParams{UserID: id, TokenHash: digest(token)}); err != nil {
			t.Fatal(err)
		}
		for _, suffix := range []string{"?offset=-1", "?offset=2147483648"} {
			if runRequest(router, "GET", url+suffix, token, "", "").Code != 400 {
				t.Fatal("invalid page accepted")
			}
		}
		rec := runRequest(router, "GET", url, token, "", "")
		if want == 0 && runRequest(router, "GET", "/v1/runs/"+runID+"/stream", token, "", "").Code != 404 {
			t.Fatal("foreign stream accessible")
		}
		metrics := runRequest(router, "GET", "/v1/metrics", token, "", "")
		var stats struct{ Runs struct{ Count int } }
		if metrics.Code != 200 || json.Unmarshal(metrics.Body.Bytes(), &stats) != nil || stats.Runs.Count != want {
			t.Fatal("wrong metrics scope", metrics.Body.String())
		}
		var view struct {
			Total, Queued, Agents int
			Runs, Days            []json.RawMessage
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &view) != nil || view.Total != want || view.Agents != want || view.Queued != want || len(view.Runs) != want || len(view.Days) != want || strings.Contains(rec.Body.String(), "instructions") {
			t.Fatalf("bad owner view %d %s", rec.Code, rec.Body.String())
		}
	}
}

type probeTransport func(*http.Request) (*http.Response, error)

func (f probeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestLabFailureEvidence(t *testing.T) {
	key := strings.Repeat("a", 64)
	t.Setenv("AGENTOS_DEMO_KEY", key)
	old := labClient.Transport
	defer func() { labClient.Transport = old }()
	for _, mode := range []string{"unreachable", "unsigned", "bad_json", "oversized", "redirect", "valid"} {
		t.Run(mode, func(t *testing.T) {
			attempts := 0
			labClient.Transport = probeTransport(func(r *http.Request) (*http.Response, error) {
				attempts++
				if mode == "unreachable" {
					return nil, context.DeadlineExceeded
				}
				body := `{"http":200}`
				if mode == "bad_json" {
					body = "{"
				}
				if mode == "oversized" {
					body += strings.Repeat(" ", 1024)
				}
				res := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
				if mode == "redirect" {
					res.StatusCode = 307
					res.Header.Set("Location", "/other")
				}
				if mode != "unsigned" {
					res.Header.Set("X-Signature", demo.Sign(key, "response|check_service_health||"+r.Header.Get("X-Nonce")+"|"+body))
				}
				return res, nil
			})
			out, err := probeLab(context.Background(), "check_service_health", demo.Backend, "")
			if err != nil || attempts != 1 || strings.Contains(string(out), "unavailable") != (mode != "valid") {
				t.Fatalf("%s %v attempts %d", out, err, attempts)
			}
		})
	}
}
