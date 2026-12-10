package seed

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
)

type Options struct {
	Force   bool // seed even when people already exist
	Extra   int  // generated extra staff (default 92 so the directory reaches 120)
	History bool // play the request history
}

type Result struct {
	Skipped  bool
	People   int
	Requests int
	Audit    int64
	Verified bool
}

// Run builds Orvane Group on a migrated database. Without Force it does nothing when people already exist.
func Run(ctx context.Context, pool *pgxpool.Pool, cfg config.Config, opt Options, log *slog.Logger) (Result, error) {
	var res Result
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return res, err
	}
	if n > 0 && !opt.Force {
		res.Skipped, res.People = true, n
		return res, nil
	}
	if opt.Extra == 0 {
		opt.Extra = 92
	}
	now := time.Now().UTC().Truncate(time.Second)
	asOf := now.AddDate(0, 0, -45).Format("2006-01-02")
	tx, err := pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	ids, err := Base(ctx, tx, asOf, opt.Extra)
	if err == nil { // and every month that has ended since
		for back := 0; back <= 1 && err == nil; back++ {
			err = monthEndRates(ctx, tx, now.Format("2006-01-02"), back+1)
		}
	}
	if err != nil {
		_ = tx.Rollback(ctx)
		return res, err
	}
	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	res.People = len(ids)
	log.Info("directory built", "people", len(ids))
	if !opt.History {
		return res, nil
	}
	clk := clock.NewFake(now.AddDate(0, 0, -45))
	core := app.New(pool, cfg, clk)
	cats, projs := map[string]string{}, map[string]string{}
	for q, m := range map[string]map[string]string{`SELECT code, id::text FROM categories`: cats, `SELECT code, id::text FROM projects`: projs} {
		rows, err := pool.Query(ctx, q)
		if err != nil {
			return res, err
		}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				rows.Close()
				return res, err
			}
			m[k] = v
		}
		rows.Close()
	}
	h := &History{App: core, Clk: clk, Ctx: ctx, IDs: ids, Cats: cats, Proj: projs, Now: now}
	h.Plan()
	if err := h.Run(); err != nil {
		return res, err
	}
	// The history is the past: mark its events as published so the notifier does not email it all again.
	if _, err := pool.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE published_at IS NULL`); err != nil {
		return res, err
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM requests`).Scan(&res.Requests); err != nil {
		return res, err
	}
	v, err := core.VerifyAudit(ctx)
	if err != nil {
		return res, err
	}
	res.Audit, res.Verified = v.Checked, v.OK
	log.Info("seed complete", "requests", res.Requests, "audit_entries", res.Audit, "chain_ok", res.Verified)
	if !res.Verified {
		return res, fmt.Errorf("audit chain does not verify after seeding: %s", v.Message)
	}
	return res, nil
}
