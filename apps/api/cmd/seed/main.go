// Command seed builds Orvane Group: people, sites, categories, projects and trips, FX, policy v1 and about sixty requests
// in every state. It writes through the same commands as the API, so the audit chain and the outbox are real.
// Goose-independent: it only needs the migrated schema (the API migrates on start; or run it with --migrate).
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/moeidsaleem/preflight/apps/api/db"
	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/seed"
)

func main() {
	migrate := flag.Bool("migrate", true, "apply migrations first")
	force := flag.Bool("force", false, "seed even if people already exist (adds nothing if emails collide)")
	extra := flag.Int("extra", 93, "generated extra staff so the directory reaches about 120")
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

	var n int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n))
	if n > 0 && !*force {
		log.Info("already seeded, nothing to do", "users", n)
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	asOf := now.AddDate(0, 0, -45).Format("2006-01-02")
	tx, err := pool.Begin(ctx)
	must(err)
	ids, err := seed.Base(ctx, tx, asOf, *extra)
	must(err)
	must(tx.Commit(ctx))
	log.Info("directory", "people", len(ids))

	if !*history {
		return
	}
	clk := clock.NewFake(now.AddDate(0, 0, -45))
	core := app.New(pool, cfg, clk)
	cats, projs := map[string]string{}, map[string]string{}
	load := func(q string, m map[string]string) {
		rows, err := pool.Query(ctx, q)
		must(err)
		defer rows.Close()
		for rows.Next() {
			var k, v string
			must(rows.Scan(&k, &v))
			m[k] = v
		}
	}
	load(`SELECT code, id::text FROM categories`, cats)
	load(`SELECT code, id::text FROM projects`, projs)
	h := &seed.History{App: core, Clk: clk, Ctx: ctx, IDs: ids, Cats: cats, Proj: projs, Now: now}
	h.Plan()
	must(h.Run())

	// The history is the past: mark its events as published so the notifier does not email it all again.
	if _, err := pool.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE published_at IS NULL`); err != nil {
		must(err)
	}
	var reqs int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM requests`).Scan(&reqs))
	v, err := core.VerifyAudit(ctx)
	must(err)
	fmt.Printf("seed ok: %d people, %d requests, audit chain %d entries, verifies=%v\n", len(ids), reqs, v.Checked, v.OK)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}
