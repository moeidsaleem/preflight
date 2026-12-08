package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/seed"
)

type world struct {
	t     *testing.T
	ctx   context.Context
	pool  *pgxpool.Pool
	app   *app.App
	clk   *clock.Fake
	ids   map[string]string
	cats  map[string]string
	projs map[string]string
}

var start = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

func newWorld(t *testing.T) *world {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := context.Background()
	w := &world{t: t, ctx: ctx, pool: pool, clk: clock.NewFake(start), cats: map[string]string{}, projs: map[string]string{}}
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	w.ids, err = seed.Base(ctx, tx, "2026-12-01", 5)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))
	w.app = app.New(pool, config.Config{}, w.clk)
	rows, err := pool.Query(ctx, `SELECT code, id::text FROM categories`)
	require.NoError(t, err)
	for rows.Next() {
		var c, id string
		require.NoError(t, rows.Scan(&c, &id))
		w.cats[c] = id
	}
	rows.Close()
	rows, err = pool.Query(ctx, `SELECT code, id::text FROM projects`)
	require.NoError(t, err)
	for rows.Next() {
		var c, id string
		require.NoError(t, rows.Scan(&c, &id))
		w.projs[c] = id
	}
	rows.Close()
	return w
}

func (w *world) user(handle string) app.User {
	w.t.Helper()
	id, ok := w.ids[handle]
	require.True(w.t, ok, "unknown person %s", handle)
	u, err := w.app.UserByID(w.ctx, id)
	require.NoError(w.t, err)
	return u
}

func usd(whole int64) money.Money { return money.Money{Amount: whole * 100, Currency: "USD"} }

// raise creates and submits a request. quote: no-quote reason is used so no upload is needed.
func (w *world) raise(who, cat string, amount money.Money, mod func(*app.RequestInput)) app.RequestDetail {
	w.t.Helper()
	reason := "Supplier issues none"
	in := app.RequestInput{Title: "Test request", CategoryID: w.cats[cat], Amount: amount, TermMonths: 1, NoQuoteReason: &reason}
	if mod != nil {
		mod(&in)
	}
	u := w.user(who)
	d, err := w.app.CreateRequest(w.ctx, u, in)
	require.NoError(w.t, err)
	d, err = w.app.Submit(w.ctx, u, d.ID, d.Version)
	require.NoError(w.t, err)
	return d
}

func (w *world) pending(d app.RequestDetail) app.Step {
	w.t.Helper()
	for _, s := range d.Steps {
		if s.Status == "pending" && !s.Superseded {
			return s
		}
	}
	w.t.Fatalf("no pending step on %s: %+v", d.Number, d.Steps)
	return app.Step{}
}

func (w *world) approve(who string, d app.RequestDetail) app.RequestDetail {
	w.t.Helper()
	s := w.pending(d)
	out, err := w.app.Approve(w.ctx, w.user(who), s.ID, d.Version, app.ApproveInput{RevisionHash: d.Revision.ContentHash, ConfirmHold: true})
	require.NoError(w.t, err)
	return out
}

func (w *world) mustProblem(err error, code string) {
	w.t.Helper()
	p, ok := app.AsProblem(err)
	require.True(w.t, ok, "want problem %s, got %v", code, err)
	require.Equal(w.t, code, p.Code, p.Error())
}

var _ pgx.Tx

func (w *world) handleOf(id string) string {
	for h, i := range w.ids {
		if i == id {
			return h
		}
	}
	return ""
}

func app_money(cur string, minor int64) money.Money { return money.Money{Amount: minor, Currency: cur} }

func dbteardown() { dbtest.Terminate() }
