package projections_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/outbox"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/projections"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
)

func TestMain(m *testing.M) {
	c := m.Run()
	dbtest.Terminate()
	os.Exit(c)
}

func ev(t *testing.T, typ string, r testkit.Req) cloudevent.Event {
	return testkit.Event(t, typ, r.ID, map[string]any{"request_id": r.ID, "number": r.Number})
}

func TestProjectorKeepsFactsAndRebuildGivesSameTotals(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	ctx := context.Background()

	a := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 1200000, "USD", 1, false)
	b := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "approved", 300000, "USD", 3, false)
	c := testkit.NewRequest(t, pool, org, org.Priya, org.CatTravel, "paid", 450000, "USD", 1, false)
	d := testkit.NewRequest(t, pool, org, org.Priya, org.CatTravel, "draft", 99999, "USD", 1, false)
	testkit.Exec(t, pool, `UPDATE requests SET approved_at = now() WHERE id IN ($1,$2)`, b.ID, c.ID)
	testkit.Exec(t, pool, `INSERT INTO payments (request_id, invoice_ref, paid_usd_minor, paid_at) VALUES ($1,'INV-1',450000,now())`, c.ID)
	for _, e := range []cloudevent.Event{ev(t, cloudevent.RequestSubmitted, a), ev(t, cloudevent.RequestApproved, b), ev(t, cloudevent.PaymentRecorded, c), ev(t, cloudevent.RequestSubmitted, d)} {
		testkit.Publish(t, pool, e)
	}
	in := bus.NewInline(bus.Options{Seen: bus.PGSeen{Pool: pool}})
	in.Register(projections.BusConsumer(pool))
	_, err := (&outbox.Relay{Pool: pool, Pub: in}).Drain(ctx)
	require.NoError(t, err)

	require.Equal(t, 3, testkit.Count(t, pool, `SELECT count(*) FROM spend_facts`), "drafts are not spend")
	require.Equal(t, 900000, testkit.Count(t, pool, `SELECT sum(total_usd_minor)::int FROM spend_facts WHERE request_id=$1`, b.ID), "3-year contract counts full value")
	require.Equal(t, 450000, testkit.Count(t, pool, `SELECT paid_usd_minor FROM spend_facts WHERE request_id=$1`, c.ID))
	require.Equal(t, "TRAVEL", func() string {
		var code string
		require.NoError(t, pool.QueryRow(ctx, `SELECT ca.code FROM spend_facts f JOIN categories ca ON ca.id=f.category_id WHERE f.request_id=$1`, c.ID).Scan(&code))
		return code
	}())

	// duplicate delivery of an already-processed event changes nothing and does not double count
	require.NoError(t, in.Publish(ctx, ev(t, cloudevent.RequestApproved, b)))
	require.Equal(t, 3, testkit.Count(t, pool, `SELECT count(*) FROM spend_facts`))

	// demo: wipe, then rebuild from the event log; the totals are the same
	wiped, err := projections.Rebuild(ctx, pool, true)
	require.NoError(t, err)
	require.Zero(t, testkit.Count(t, pool, `SELECT count(*) FROM spend_facts`))
	require.Equal(t, 3, wiped.Before.Facts)

	res, err := projections.Rebuild(ctx, pool, false)
	require.NoError(t, err)
	require.Equal(t, 3, testkit.Count(t, pool, `SELECT count(*) FROM spend_facts`))
	require.Equal(t, 4, res.Requests)
	require.Equal(t, 4, res.Events)
	require.Equal(t, int64(1200000+900000+450000), res.After.TotalUSDMinor)
	require.Equal(t, int64(450000), res.After.PaidUSDMinor)

	// rebuild after a wipe-and-rebuild is the same as the live table
	res2, err := projections.Rebuild(ctx, pool, false)
	require.NoError(t, err)
	require.True(t, res2.Match, "before == after: %+v", res2)
}

func TestRequestMovingBackToDraftLeavesTheProjection(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	a := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100, "USD", 1, false)
	in := bus.NewInline(bus.Options{Seen: bus.PGSeen{Pool: pool}})
	in.Register(projections.BusConsumer(pool))
	require.NoError(t, in.Publish(context.Background(), ev(t, cloudevent.RequestSubmitted, a)))
	require.Equal(t, 1, testkit.Count(t, pool, `SELECT count(*) FROM spend_facts`))
	testkit.Exec(t, pool, `UPDATE requests SET status='draft' WHERE id=$1`, a.ID)
	require.NoError(t, in.Publish(context.Background(), ev(t, cloudevent.ChangesRequested, a)))
	require.Zero(t, testkit.Count(t, pool, `SELECT count(*) FROM spend_facts`))
	_ = time.Now
}

func TestWithdrawnRequestLeavesProjectionAndClosedStaysCounted(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	ctx := context.Background()
	w := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 1000, "USD", 1, false)
	c := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "paid", 2000, "USD", 1, false)
	in := bus.NewInline(bus.Options{Seen: bus.PGSeen{Pool: pool}})
	in.Register(projections.BusConsumer(pool))
	require.NoError(t, in.Publish(ctx, ev(t, cloudevent.RequestSubmitted, w)))
	require.NoError(t, in.Publish(ctx, ev(t, cloudevent.PaymentRecorded, c)))
	require.Equal(t, 2, testkit.Count(t, pool, `SELECT count(*) FROM spend_facts`))
	testkit.Exec(t, pool, `UPDATE requests SET status='withdrawn' WHERE id=$1`, w.ID)
	testkit.Exec(t, pool, `UPDATE requests SET status='closed' WHERE id=$1`, c.ID)
	require.NoError(t, in.Publish(ctx, ev(t, cloudevent.RequestWithdrawn, w)))
	require.NoError(t, in.Publish(ctx, ev(t, cloudevent.RequestClosed, c)))
	require.Equal(t, 0, testkit.Count(t, pool, `SELECT count(*) FROM spend_facts WHERE request_id=$1`, w.ID), "withdrawn leaves the projection")
	require.Equal(t, 1, testkit.Count(t, pool, `SELECT count(*) FROM spend_facts WHERE request_id=$1 AND status='closed'`, c.ID))
}
