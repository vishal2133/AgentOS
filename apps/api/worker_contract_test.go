package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Only the synthetic GET response crosses the boundary. Never forward the
// operator session, API key or database environment to the worker.
func checkWorkerContract(t *testing.T, body string) {
	t.Helper()
	python := os.Getenv("AGENTOS_TEST_PYTHON")
	if python == "" {
		t.Skip("set AGENTOS_TEST_PYTHON to the absolute worker interpreter path")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-m", "tests.contract_probe")
	cmd.Dir = "../worker"
	cmd.Env = []string{"PYTHONUTF8=1"}
	cmd.Stdin = strings.NewReader(body)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worker contract failed: %v\n%s", err, output)
	}
}
