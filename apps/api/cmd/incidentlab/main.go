// Two isolated PID 1 services. Only the simulator can request its own exit.
package main

import (
	"crypto/hmac"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"agentos.local/api/internal/demo"
)

var history struct {
	sync.Mutex
	entries []string
}
var client = http.Client{Timeout: 500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func backendHealth() int {
	code := 500
	resp, err := client.Get("http://dependency:8080/health")
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode == 200 {
			code = 200
		}
	}
	entry := "database unavailable"
	if code == 200 {
		entry = "database reachable"
	}
	history.Lock()
	defer history.Unlock()
	history.entries = append(history.entries, entry)
	if len(history.entries) > 3 {
		history.entries = history.entries[1:]
	}
	log.Print(entry)
	return code
}

const marker = "/tmp/restart-receipt"

var opPattern = regexp.MustCompile("^[0-9a-f-]{36}/[0-9]{1,2}$")
var restartMu sync.Mutex

func restart(op string, healthy bool) string {
	restartMu.Lock()
	defer restartMu.Unlock()
	if !opPattern.MatchString(op) {
		return "rejected"
	}
	if prior, err := os.ReadFile(marker); err == nil {
		if string(prior) == op {
			return "accepted"
		}
		return "already_handled"
	}
	if healthy {
		return "already_healthy"
	}
	// The writable layer survives a Docker restart. Never schedule a second exit.
	file, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "failed"
	}
	_, err = file.WriteString(op)
	if file.Close() != nil || err != nil {
		return "failed"
	}
	time.AfterFunc(100*time.Millisecond, func() { os.Exit(1) })
	return "accepted"
}

func metrics() demo.Observation {
	memory, _ := os.ReadFile("/sys/fs/cgroup/memory.current")
	cpu, _ := os.ReadFile("/sys/fs/cgroup/cpu.stat")
	n, err := strconv.ParseInt(strings.TrimSpace(string(memory)), 10, 64)
	var us int64
	if _, scanErr := fmt.Sscanf(string(cpu), "usage_usec %d", &us); err != nil || scanErr != nil {
		return demo.Observation{State: "unavailable"}
	}
	return demo.Observation{Memory: n, CPU: us}
}

func main() {
	key := os.Getenv("AGENTOS_DEMO_KEY")
	if len(key) != 64 || len(os.Args) != 2 {
		log.Fatal("missing lab configuration")
	}
	db := os.Args[1] == "dependency"
	_, err := os.Stat(marker)
	healthy := err == nil
	health := func() int {
		if !db {
			return backendHealth()
		}
		if healthy {
			return 200
		}
		return 503
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(health()) })
	mux.HandleFunc("POST /probe/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		op := r.Header.Get("X-Operation")
		nonce := r.Header.Get("X-Nonce")
		data := name + "|" + op + "|" + nonce
		if !hmac.Equal([]byte(r.Header.Get("X-Signature")), []byte(demo.Sign(key, "request|"+data))) {
			w.WriteHeader(403)
			return
		}
		var result demo.Observation
		switch {
		case db && name == demo.Restart:
			result.State = restart(op, healthy)
		case db && name == "check_dependency_health", !db && name == "check_service_health":
			result.HTTP = health()
		case !db && name == "get_container_status":
			result.State = "running"
		case !db && name == "get_application_logs":
			history.Lock()
			result.Logs = append([]string(nil), history.entries...)
			history.Unlock()
		case !db && name == "get_resource_metrics":
			result = metrics()
		default:
			w.WriteHeader(404)
			return
		}
		body, _ := json.Marshal(result)
		w.Header().Set("X-Signature", demo.Sign(key, "response|"+data+"|"+string(body)))
		w.Write(body)
	})
	log.Fatal((&http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 2 * time.Second, WriteTimeout: 3 * time.Second, MaxHeaderBytes: 4096}).ListenAndServe())
}
