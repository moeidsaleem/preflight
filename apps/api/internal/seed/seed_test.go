package seed_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/seed"
)

func TestMain(m *testing.M) {
	code := m.Run()
	dbtest.Terminate()
	os.Exit(code)
}

func TestSeedBuildsOrvane(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	ids, err := seed.Base(ctx, tx, now.AddDate(0, 0, -45).Format("2006-01-02"), 92)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))
	clk := clock.NewFake(now.AddDate(0, 0, -45))
	core := app.New(pool, config.Config{StorageDir: t.TempDir()}, clk)
	cats, projs := map[string]string{}, map[string]string{}
	for q, m := range map[string]map[string]string{`SELECT code, id::text FROM categories`: cats, `SELECT code, id::text FROM projects`: projs} {
		rows, err := pool.Query(ctx, q)
		require.NoError(t, err)
		for rows.Next() {
			var k, v string
			require.NoError(t, rows.Scan(&k, &v))
			m[k] = v
		}
		rows.Close()
	}
	h := &seed.History{App: core, Clk: clk, Ctx: ctx, IDs: ids, Cats: cats, Proj: projs, Now: now}
	h.Plan()
	require.NoError(t, h.Run())

	var people, reqs int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&people))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM requests`).Scan(&reqs))
	require.GreaterOrEqual(t, people, 110)
	require.GreaterOrEqual(t, reqs, 55)
	var replacing int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM requests WHERE replaces_request_id IS NOT NULL`).Scan(&replacing))
	require.Positive(t, replacing, "a higher figure raised as a linked request")
	rows, err := pool.Query(ctx, `SELECT status, count(*) FROM requests GROUP BY 1`)
	require.NoError(t, err)
	got := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		require.NoError(t, rows.Scan(&s, &n))
		got[s] = n
	}
	rows.Close()
	for _, s := range []string{"draft", "submitted", "in_review", "changes_requested", "approved", "invoiced", "paid", "closed", "rejected", "withdrawn", "cancelled"} {
		require.Positive(t, got[s], "no %s request in the seed: %v", s, got)
	}
	v, err := core.VerifyAudit(ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
	var split, after, sensitive, recurring, onBehalf int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE split_flag), count(*) FILTER (WHERE after_the_fact), count(*) FILTER (WHERE sensitive), count(*) FILTER (WHERE recurring) FROM requests`).Scan(&split, &after, &sensitive, &recurring))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM approval_steps WHERE on_behalf_of IS NOT NULL`).Scan(&onBehalf))
	require.Positive(t, split)
	require.Positive(t, after)
	require.Positive(t, sensitive)
	require.Positive(t, recurring)
	require.Positive(t, onBehalf, "a decision recorded on behalf of someone")
	t.Logf("people=%d requests=%d states=%v audit=%d", people, reqs, got, v.Checked)
}
