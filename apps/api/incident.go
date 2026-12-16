package main

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"time"

	"agentos.local/api/internal/db"
	"agentos.local/api/internal/demo"
)

var labClient = http.Client{
	Timeout:       time.Second,
	Transport:     &http.Transport{DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func restartProposed(history []db.ReadStepsRow) bool {
	for _, s := range history {
		if s.Kind != "tools" {
			continue
		}
		var batch struct{ Calls []struct{ Name string } }
		if json.Unmarshal(s.Payload, &batch) != nil {
			continue
		}
		for _, call := range batch.Calls {
			if call.Name == demo.Restart {
				return true
			}
		}
	}
	return false
}

// Reconstruct evidence from committed Go observations, never from a diagnosis
// supplied by a worker. The restart must be a separate, single-call batch.
func restartJustified(history []db.ReadStepsRow) bool {
	if len(history) < 9 || restartProposed(history[:len(history)-1]) {
		return false
	}
	var batch struct{ Calls []struct{ Name string } }
	last := history[len(history)-1]
	if last.Kind != "tools" || json.Unmarshal(last.Payload, &batch) != nil || len(batch.Calls) != 1 || batch.Calls[0].Name != demo.Restart {
		return false
	}
	var names []string
	var evidence []demo.Observation
	for _, s := range history[:len(history)-1] {
		switch s.Kind {
		case "tools":
			if json.Unmarshal(s.Payload, &batch) != nil {
				return false
			}
			for _, call := range batch.Calls {
				names = append(names, call.Name)
			}
		case "tool_result":
			var obs demo.Observation
			if json.Unmarshal(s.Payload, &obs) != nil {
				return false
			}
			evidence = append(evidence, obs)
		}
	}
	expected := []string{"get_container_status", "check_service_health", "get_application_logs", "get_resource_metrics", "check_dependency_health"}
	if len(names) != len(expected) || len(evidence) != len(expected) {
		return false
	}
	for i, name := range names {
		if name != expected[i] {
			return false
		}
	}
	logs := evidence[2].Logs
	return evidence[0].State == "running" && evidence[1].HTTP == 500 && len(logs) > 0 && logs[len(logs)-1] == "database unavailable" && evidence[4].HTTP == 503
}

func demoInstance() string {
	key := os.Getenv("AGENTOS_DEMO_KEY")
	if !workerSecret.MatchString(key) {
		return ""
	}
	return demo.Sign(key, "instance")
}

func init() {
	for _, name := range []string{"get_container_status", "get_application_logs", "get_resource_metrics", "check_service_health", "check_dependency_health", demo.Restart} {
		target := demo.Backend
		if name == "check_dependency_health" || name == demo.Restart {
			target = demo.Dependency
		}
		registry[name] = registeredTool{
			version: 1, lab: true, mandatory: name == demo.Restart,
			valid: func(args map[string]string) bool { return len(args) == 1 && args["service"] == target },
			execute: func(ctx context.Context, _ *db.Queries, _ map[string]string, op string) (json.RawMessage, error) {
				return probeLab(ctx, name, target, op)
			},
		}
	}
}

func probeLab(ctx context.Context, name, target, op string) (json.RawMessage, error) {
	key := os.Getenv("AGENTOS_DEMO_KEY")
	if !workerSecret.MatchString(key) {
		return nil, errToolDenied
	}
	base, dependency := "http://127.0.0.1:18091", "http://127.0.0.1:18092"
	if os.Getenv("AGENTOS_CONTAINER") == "1" {
		base, dependency = "http://backend:8080", "http://dependency:8080"
	}
	if target == demo.Dependency {
		base = dependency
	}
	attempts := 1
	if name == "check_dependency_health" && op != "" {
		attempts = 9
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
	}
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(220 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, "POST", base+"/probe/"+name, nil)
		if err != nil {
			return nil, err
		}
		nonce := secret("")
		data := name + "|" + op + "|" + nonce
		req.Header.Set("X-Nonce", nonce)
		req.Header.Set("X-Operation", op)
		req.Header.Set("X-Signature", demo.Sign(key, "request|"+data))
		resp, err := labClient.Do(req)
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 1025))
		resp.Body.Close()
		if err != nil || len(raw) > 1024 || resp.StatusCode != 200 || !hmac.Equal([]byte(resp.Header.Get("X-Signature")), []byte(demo.Sign(key, "response|"+data+"|"+string(raw)))) {
			break
		}
		var obs demo.Observation
		if json.Unmarshal(raw, &obs) != nil {
			break
		}
		if name == "check_dependency_health" && obs.HTTP == 503 && i < attempts-1 && op != "" {
			// A restart request can return just before PID 1 exits.
			continue
		}
		return json.Marshal(obs)
	}
	return json.RawMessage(`{"state":"unavailable"}`), nil
}
