// Command seed builds Orvane Group: people, sites, categories, projects and trips, FX, policy v1 and about sixty requests
// in every state. It writes through the same commands as the API, so the audit chain and the outbox are real.
// The same code runs as `preflight seed` inside the image and as SEED_ON_START=true.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/moeidsaleem/preflight/apps/api/db"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/seed"
)

func main() {
	migrate := flag.Bool("migrate", true, "apply migrations first")
	force := flag.Bool("force", false, "seed even if people already exist")
	extra := flag.Int("extra", 92, "generated extra staff so the directory reaches about 120")
	history := flag.Bool("history", true, "play the request history")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg := config.Load()
	ctx := context.Background()
	if *migrate {
		sqlDB, err := sql.Open("pgx", cfg.DatabaseURL)
		must(err)
		goose.SetBaseFS(db.Migrations)
		goose.SetLogger(goose.NopLogger())
		must(goose.SetDialect("postgres"))
		must(goose.Up(sqlDB, "migrations"))
		_ = sqlDB.Close()
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	must(err)
	defer pool.Close()
	res, err := seed.Run(ctx, pool, cfg, seed.Options{Force: *force, Extra: *extra, History: *history}, log)
	must(err)
	if res.Skipped {
		fmt.Printf("already seeded (%d people), nothing to do\n", res.People)
		return
	}
	fmt.Printf("seed ok: %d people, %d requests, audit chain %d entries, verifies=%v\n", res.People, res.Requests, res.Audit, res.Verified)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}
