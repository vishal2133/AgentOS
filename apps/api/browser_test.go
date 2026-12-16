package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// Only called inside the disposable queue database, after other queue checks.
func testBrowser(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	password := secret("")
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO users(email,password_hash) VALUES($1,$2)", operator, string(hash)); err != nil {
		t.Fatal(err)
	}
	worker := fmt.Sprintf("%x", digest(secret("")))
	server := httptest.NewServer(withWorkers(newRouter(nil, pool), pool, worker))
	defer server.Close()
	cmd := exec.CommandContext(ctx, "node", "browser.mjs")
	cmd.Dir = "../web"
	for _, name := range []string{"PATH", "SYSTEMROOT", "TEMP", "TMP", "LOCALAPPDATA", "USERPROFILE", "ProgramFiles", "ProgramFiles(x86)", "AGENTOS_TEST_PYTHON"} {
		cmd.Env = append(cmd.Env, name+"="+os.Getenv(name))
	}
	cmd.Env = append(cmd.Env, "TEST_URL="+server.URL, "TEST_PASSWORD="+password, "AGENTOS_WORKER_TOKEN="+worker)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}
