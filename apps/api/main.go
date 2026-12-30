package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"agentos.local/api/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	defer nativeControls.close()
	port := flag.Uint("port", 18080, "local HTTP port")
	setup := flag.Bool("bootstrap", false, "create the first local operator and exit")
	flag.Parse()
	pool := localPool()
	defer pool.Close()
	queries := db.New(pool)
	if *setup {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		password, err := bootstrap(ctx, queries)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(password)
		return
	}
	check := func(ctx context.Context) error {
		_, err := pool.Exec(ctx, "SELECT u.id, k.name, s.expires_at, a.id, r.id, j.id, s2.sequence, f.attempt, e.sequence, p.expires_at, au.id FROM users u, api_keys k, operator_sessions s, agents a, agent_runs r, jobs j, run_steps s2, job_failures f, run_events e, pending_tool_actions p, audit_events au LIMIT 0")
		return err
	}
	host := "127.0.0.1"
	if os.Getenv("AGENTOS_CONTAINER") == "1" {
		host = "0.0.0.0"
	}
	server := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", host, *port),
		Handler:           withWorkers(newRouter(check, pool), pool, os.Getenv("AGENTOS_WORKER_TOKEN")),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if nativeDesktop() != nil {
		go nativeControls.warm()
		server.WriteTimeout = 65 * time.Second
	}
	os.Unsetenv("GROQ_API_KEY")
	if os.Getenv("AGENTOS_WORKER_TOKEN") != "" {
		go watchSchedules(context.Background(), pool)
	}
	go watchLeases(context.Background(), pool, os.Getenv("AGENTOS_WORKER_TOKEN") != "")
	log.Printf("Starting AgentOS API at http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func localPool() *pgxpool.Pool {
	cfg, err := pgxpool.ParseConfig("postgres://agentos_api@127.0.0.1:15432/agentos?sslmode=disable")
	if err != nil {
		log.Fatal("invalid local database configuration")
	}
	cfg.ConnConfig.Password = os.Getenv("AGENTOS_PASSWORD")
	if os.Getenv("AGENTOS_CONTAINER") == "1" {
		cfg.ConnConfig.Host, cfg.ConnConfig.Port = "db", 5432
	}
	if cfg.ConnConfig.Password == "" {
		log.Fatal("run ../../dev.ps1 first")
	}
	cfg.MaxConns = 5
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		log.Fatal("cannot initialize database pool")
	}
	return pool
}

type database interface {
	db.DBTX
	Begin(context.Context) (pgx.Tx, error)
}

func newRouter(check func(context.Context) error, store database) http.Handler {
	router := chi.NewRouter()
	router.Route("/v1", (&authAPI{q: db.New(store), store: store, desktop: nativeDesktop()}).routes)
	router.Get("/health", health)
	router.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		if check(ctx) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"status":"unavailable"}`))
			return
		}
		w.Write([]byte(`{"status":"ready"}`))
	})
	return router
}

func health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ok"}`))
}
