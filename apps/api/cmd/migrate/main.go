package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	cfg, err := pgx.ParseConfig("postgres://postgres@127.0.0.1:15432/agentos?sslmode=disable")
	if err != nil {
		log.Fatal("invalid local database configuration")
	}
	cfg.Password = os.Getenv("POSTGRES_PASSWORD")
	if os.Getenv("AGENTOS_CONTAINER") == "1" {
		cfg.Host, cfg.Port = "db", 5432
	}
	if cfg.Password == "" {
		log.Fatal("run ../../dev.ps1 -Migration first")
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatal(err)
	}
	if err := goose.UpContext(ctx, db, "../../database/migrations"); err != nil {
		log.Fatal(err)
	}
}
