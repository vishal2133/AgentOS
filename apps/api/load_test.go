package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"agentos.local/api/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const loadSlots = 10
const loadRuns = 100

// Nearest rank in milliseconds. Preserve raw samples for later analysis.
func distribution(ms []float64) map[string]any {
	sorted := slices.Sorted(slices.Values(ms))
	out := map[string]any{"n": len(ms), "samples_ms": ms}
	if len(ms) > 0 {
		for _, p := range []int{50, 95, 99, 100} {
			out[fmt.Sprintf("p%d_ms", p)] = sorted[(p*len(ms)+99)/100-1]
		}
	}
	return out
}

func TestLoadPercentiles(t *testing.T) {
	values := make([]float64, 100)
	for i := range values {
		values[i] = float64(100 - i)
	}
	if distribution(values)["p95_ms"] != float64(95) || values[0] != 100 || distribution(nil)["p95_ms"] != nil {
		t.Fatal("nearest rank or sample order")
	}
}

type loadClient struct {
	base, key, submit string
	http              *http.Client
}

func (c loadClient) request(ctx context.Context, method, path, task string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, strings.NewReader(task))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8192))
	if err != nil {
		return "", err
	}
	var receipt struct {
		ID     string `json:"run_id"`
		Status string
	}
	if json.Unmarshal(body, &receipt) != nil || receipt.ID == "" || receipt.Status != "queued" ||
		(method == "POST" && res.StatusCode != 202) || (method == "GET" && (res.StatusCode != 200 || path != "/v1/runs/"+receipt.ID)) {
		return "", fmt.Errorf("%s HTTP %d with invalid receipt", method, res.StatusCode)
	}
	return receipt.ID, nil
}

// Closed-loop clients, one outstanding request per client, no retries.
func (c loadClient) wave(t *testing.T, ctx context.Context, report map[string]any, name string, ids []string, read bool) {
	t.Helper()
	samples := make([]float64, len(ids))
	failures := make([]string, len(ids))
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for slot := range loadSlots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			for i := slot; i < len(ids); i += loadSlots {
				method, path, body := "POST", c.submit, fmt.Sprintf(`{"task":"%s-%d"}`, name, i)
				if read {
					method, path, body = "GET", "/v1/runs/"+ids[i], ""
				}
				start := time.Now()
				id, err := c.request(ctx, method, path, body)
				samples[i] = float64(time.Since(start).Microseconds()) / 1000
				if err != nil {
					failures[i] = err.Error()
				} else {
					ids[i] = id
				}
			}
		}()
	}
	started := time.Now()
	close(gate)
	wg.Wait()
	elapsed := time.Since(started).Seconds()
	stats := distribution(samples)
	report[name] = stats
	errs := map[string]int{}
	unique := map[string]bool{}
	for i, msg := range failures {
		if msg != "" {
			errs[msg]++
		} else {
			unique[ids[i]] = true
		}
	}
	stats["errors"] = errs
	stats["unique_runs"] = len(unique)
	stats["requests_per_second"] = float64(len(ids)) / elapsed
	if len(unique) != len(ids) {
		t.Fatalf("%s: %d distinct successes for %d requests, errors %v", name, len(unique), len(ids), errs)
	}
	if len(ids) == loadRuns {
		stats["below_200ms"] = stats["p95_ms"].(float64) < 200
		t.Logf("%s: %d requests, %.1f req/s, p50 %.2f ms, p95 %.2f ms, p99 %.2f ms, target met: %v", name, len(ids), stats["requests_per_second"], stats["p50_ms"], stats["p95_ms"], stats["p99_ms"], stats["below_200ms"])
	}
}

func runLoadWorker(t *testing.T, ctx context.Context, url, token, mode string, batches int) {
	t.Helper()
	cmd := exec.CommandContext(ctx, os.Getenv("AGENTOS_TEST_PYTHON"), "-m", "tests.load_probe", strings.TrimPrefix(url, "http://127.0.0.1:"), fmt.Sprint(loadSlots), fmt.Sprint(batches), mode)
	cmd.Dir = "../worker"
	cmd.Env = []string{"PYTHONUTF8=1"}
	cmd.Stdin = strings.NewReader(token)
	output, err := cmd.CombinedOutput()
	if mode == "crash" && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 26 {
		return
	}
	if err != nil || mode == "crash" {
		t.Fatalf("worker %s: %v %s", mode, err, output)
	}
}

func testLoad(t *testing.T, ctx context.Context, pool *pgxpool.Pool, cfg *pgxpool.Config, owner pgtype.UUID, key string) {
	start := time.Now().UTC()
	report := map[string]any{"utc": start, "runs": loadRuns, "concurrency": loadSlots, "pool_size": cfg.MaxConns, "provider": "mock", "p95_target_ms": 200, "phase": "setup"}
	dir := filepath.Join("..", "..", "tmp", "load")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, start.Format("20060102T150405.000000000Z")+".json")
	defer func() {
		report["checks_passed"] = !t.Failed()
		data, err := json.MarshalIndent(report, "", "  ")
		if err == nil {
			err = os.WriteFile(path, data, 0600)
		}
		if err != nil {
			t.Error(err)
		}
		t.Log("Report:", path)
	}()
	agent, err := db.New(pool).CreateAgent(ctx, db.CreateAgentParams{UserID: owner, Name: "load-test", Instructions: "Return the task identifier.", Provider: "ollama", Model: "qwen3:4b", MaxIterations: 2, TimeoutSeconds: 90, TokenBudget: 8192})
	if err != nil {
		t.Fatal(err)
	}
	worker := fmt.Sprintf("%x", digest(secret("")))
	serve := func(db *pgxpool.Pool) *httptest.Server {
		server := httptest.NewServer(withWorkers(newRouter(nil, db), db, worker))
		t.Cleanup(server.Close)
		return server
	}
	server := serve(pool)
	transport := &http.Transport{MaxIdleConnsPerHost: loadSlots}
	defer transport.CloseIdleConnections()
	client := loadClient{server.URL, key, "/v1/agents/" + agent.ID.String() + "/runs", &http.Client{Transport: transport, Timeout: 7 * time.Second}}
	ids := make([]string, loadRuns)
	report["phase"] = "submit"
	client.wave(t, ctx, report, "submit", ids, false)
	report["phase"] = "status"
	client.wave(t, ctx, report, "status", ids, true)

	// Cancel a real SSE subscriber before workers start. Completion is checked below.
	streamPath := "/v1/runs/" + ids[0] + "/stream"
	req, err := http.NewRequestWithContext(ctx, "GET", server.URL+streamPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := client.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(res.Body)
	var first string
	for range 6 {
		line, e := reader.ReadString('\n')
		if e != nil {
			break
		}
		if strings.HasPrefix(line, "data: ") {
			first = line
			break
		}
	}
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(first, `"kind":"queued"`) {
		t.Fatal("missing SSE submission")
	}
	report["phase"] = "drain"
	began := time.Now()
	runLoadWorker(t, ctx, server.URL, worker, "load", loadRuns/loadSlots)
	drain := time.Since(began)
	var waits, durations []float64
	err = pool.QueryRow(ctx, `SELECT array_agg((extract(epoch FROM r.started_at-r.created_at)*1000)::float8),
 array_agg((extract(epoch FROM r.completed_at-r.started_at)*1000)::float8)
 FROM agent_runs r JOIN jobs j ON j.run_id=r.id WHERE r.status='completed' AND j.status='completed'
 AND j.attempts=1 AND r.result->>'answer'=r.input->>'task'
 AND (SELECT count(*) FROM run_events e WHERE e.run_id=r.id AND e.kind='completed')=1`).Scan(&waits, &durations)
	if err != nil || len(waits) != loadRuns {
		t.Fatalf("verified %d completions: %v", len(waits), err)
	}
	report["queue_wait"] = distribution(waits)
	report["execution"] = distribution(durations)
	report["drain_runs_per_second"] = loadRuns / drain.Seconds()
	t.Logf("%d mock completions, %.2f runs/s, queue p95 %.2f ms, execution p95 %.2f ms", len(waits), loadRuns/drain.Seconds(), distribution(waits)["p95_ms"], distribution(durations)["p95_ms"])

	report["phase"] = "worker crash"
	client.wave(t, ctx, report, "recovery_submit", make([]string, loadSlots), false)
	runLoadWorker(t, ctx, server.URL, worker, "crash", 1)
	crashed := time.Now()
	var id, stale string
	var count int
	err = pool.QueryRow(ctx, `SELECT count(*) OVER (), j.id::text, j.worker_id
 FROM jobs j JOIN run_steps s ON s.run_id=j.run_id
 WHERE j.status='running' AND s.kind='final' LIMIT 1`).Scan(&count, &id, &stale)
	if err != nil || count != loadSlots {
		t.Fatalf("crash checkpoint count %d: %v", count, err)
	}
	report["interrupted"] = count
	server.Close()
	pool.Close()
	fresh, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	restarted := serve(fresh)
	defer restarted.Close()
	report["phase"] = "lease expiry"
	sweep, stop := context.WithTimeout(ctx, 55*time.Second)
	defer stop()
	done := make(chan struct{})
	go func() { defer close(done); watchLeases(sweep, fresh, true) }()
	defer func() { stop(); <-done }()
	t.Log("Waiting for real lease expiry and retry backoff")
	for {
		err = fresh.QueryRow(sweep, `SELECT count(*) FROM jobs WHERE status='retry_wait' AND available_at<=now()`).Scan(&count)
		if err != nil {
			t.Fatal(err)
		}
		if count == loadSlots {
			break
		}
		if count > loadSlots {
			t.Fatal("unexpected requeues")
		}
		time.Sleep(250 * time.Millisecond)
	}
	report["retry_ready_ms"] = time.Since(crashed).Milliseconds()
	old := fmt.Sprintf(`{"worker_id":"%s","fencing_token":1,"outcome":"failed","result":{"error":"stale"}}`, stale)
	if runRequest(restarted.Config.Handler, "POST", "/internal/jobs/"+id+"/finish", worker, "", old).Code != 409 {
		t.Fatal("stale completion accepted")
	}
	report["phase"] = "resume"
	runLoadWorker(t, ctx, restarted.URL, worker, "resume", 1)
	recovered := time.Since(crashed)
	err = fresh.QueryRow(ctx, `SELECT count(*) FROM jobs j JOIN agent_runs r ON r.id=j.run_id
 WHERE j.status='completed' AND r.status='completed' AND j.attempts=2
 AND r.result->>'answer'=r.input->>'task'
 AND (SELECT count(*) FROM job_failures f WHERE f.job_id=j.id AND f.reason='lease_expired')=1
 AND (SELECT count(*) FROM run_steps s WHERE s.run_id=j.run_id AND s.kind='final')=1
 AND (SELECT count(*) FROM run_events e WHERE e.run_id=j.run_id AND e.kind='completed')=1`).Scan(&count)
	if err != nil || count != loadSlots {
		t.Fatalf("recovered %d: %v", count, err)
	}
	replay := runRequest(restarted.Config.Handler, "GET", streamPath+"?after=1", key, "", "")
	if replay.Code != 200 || !strings.Contains(replay.Body.String(), `"kind":"completed"`) || strings.Contains(replay.Body.String(), "id: 1\n") {
		t.Fatal("SSE recovery failed")
	}
	report["sse_replayed"] = true
	report["stale_finish_rejected"] = true
	report["recovered"] = count
	report["recovery_ms"] = recovered.Milliseconds()
	report["phase"] = "complete"
	t.Logf("Recovered %d jobs in %.2fs without repeated model calls", count, recovered.Seconds())
}
