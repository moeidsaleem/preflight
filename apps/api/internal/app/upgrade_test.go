package app_test

import (
	"compress/gzip"
	"context"
	"database/sql"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
)

// testdata/main-seed-4108d66.sql.gz is a pg_dump of a database built by `go run ./cmd/seed` at commit 4108d66, the last
// version 1 head, with AUDIT_HMAC_KEY=upgrade-fixture-key. All of it is invented demo data.
func v1Database(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	dsn := dbtest.Empty(t)
	f, err := os.Open("testdata/main-seed-4108d66.sql.gz")
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	require.NoError(t, err)
	dump, err := io.ReadAll(zr)
	require.NoError(t, err)
	conn, err := pgx.Connect(ctx, dsn)
	require.NoError(t, err)
	_, err = conn.PgConn().Exec(ctx, string(dump)).ReadAll()
	require.NoError(t, err)
	require.NoError(t, conn.Close(ctx))

	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	goose.SetBaseFS(nil)
	require.NoError(t, goose.SetDialect("postgres"))
	require.NoError(t, goose.Up(db, dbtest.MigrationsDir()))

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	clk := clock.NewFake(time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC))
	w := &world{t: t, ctx: ctx, pool: pool, clk: clk, ids: map[string]string{}, cats: map[string]string{}, projs: map[string]string{}}
	w.app = app.New(pool, config.Config{AuditHMACKey: "upgrade-fixture-key"}, clk)
	for q, m := range map[string]map[string]string{
		`SELECT split_part(email,'@',1), id::text FROM users`: w.ids,
		`SELECT code, id::text FROM categories`:               w.cats,
	} {
		rows, err := pool.Query(ctx, q)
		require.NoError(t, err)
		for rows.Next() {
			var k, v string
			require.NoError(t, rows.Scan(&k, &v))
			m[k] = v
		}
		rows.Close()
	}
	return w
}

func (w *world) text(q string, args ...any) string {
	w.t.Helper()
	var s string
	require.NoError(w.t, w.pool.QueryRow(w.ctx, q, args...).Scan(&s))
	return s
}

// decided is everything already decided: requests that left review, their revisions, steps and payments.
const decided = `
WITH d AS (SELECT id FROM requests WHERE status IN ('approved','invoiced','paid','closed','rejected','withdrawn','cancelled'))
SELECT md5(
  (SELECT string_agg(md5(row(r.id,r.status,r.version,r.policy_version,r.current_revision_id,r.approved_revision_id,r.approved_at,r.sensitive)::text),'' ORDER BY r.id) FROM requests r WHERE r.id IN (SELECT id FROM d))
  || (SELECT string_agg(md5(row(v.id,v.status,v.amount_minor,v.fx_rate,v.total_usd_minor,v.content_hash)::text),'' ORDER BY v.id) FROM request_revisions v WHERE v.request_id IN (SELECT id FROM d))
  || (SELECT string_agg(md5(row(s.id,s.status,s.approver_id,s.decided_by,s.decided_at,s.decided_revision_hash)::text),'' ORDER BY s.id) FROM approval_steps s WHERE s.request_id IN (SELECT id FROM d))
)`

func TestUpgradeFromV1SeededDatabase(t *testing.T) {
	w := v1Database(t)
	before, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, before.OK, before.Message)
	untouched := w.text(decided)
	oldChain := w.text(`SELECT md5(string_agg(hash,'' ORDER BY seq)) FROM audit_log`)
	pendingRevs := w.text(`SELECT string_agg(id::text, ',' ORDER BY id) FROM requests WHERE status='revision_pending'`)
	approvedAmounts := w.text(`SELECT string_agg(approved_revision_id::text, ',' ORDER BY id) FROM requests WHERE status='revision_pending'`)
	inFlight := w.text(`SELECT string_agg(id::text||':'||policy_version, ',' ORDER BY id) FROM requests WHERE status IN ('submitted','in_review')`)
	itSteps := w.text(`SELECT string_agg(s.id::text, ',') FROM approval_steps s JOIN requests r ON r.id=s.request_id WHERE s.kind='it' AND s.status IN ('pending','waiting') AND r.status IN ('submitted','in_review')`)
	require.NotEmpty(t, itSteps, "the fixture has an IT approval still open with the old approver")

	require.NoError(t, w.app.ApplyUpgrades(w.ctx))

	after, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, after.OK, after.Message)
	require.Greater(t, after.Checked, before.Checked, "every change is on the record")
	require.Equal(t, oldChain, w.text(`SELECT md5(string_agg(hash,'' ORDER BY seq)) FROM audit_log WHERE seq <= $1`, before.Checked), "no old row was rewritten")

	// requests decided before the upgrade are as they were (the two with a pending revision are checked below)
	require.Equal(t, untouched, w.text(`SELECT md5(
  (SELECT string_agg(md5(row(r.id,r.status,r.version,r.policy_version,r.current_revision_id,r.approved_revision_id,r.approved_at,r.sensitive)::text),'' ORDER BY r.id) FROM requests r WHERE r.id IN (SELECT id FROM requests WHERE status IN ('approved','invoiced','paid','closed','rejected','withdrawn','cancelled') AND NOT id = ANY(string_to_array($1,',')::uuid[])))
  || (SELECT string_agg(md5(row(v.id,v.status,v.amount_minor,v.fx_rate,v.total_usd_minor,v.content_hash)::text),'' ORDER BY v.id) FROM request_revisions v WHERE v.request_id IN (SELECT id FROM requests WHERE status IN ('approved','invoiced','paid','closed','rejected','withdrawn','cancelled') AND NOT id = ANY(string_to_array($1,',')::uuid[])))
  || (SELECT string_agg(md5(row(s.id,s.status,s.approver_id,s.decided_by,s.decided_at,s.decided_revision_hash)::text),'' ORDER BY s.id) FROM approval_steps s WHERE s.request_id IN (SELECT id FROM requests WHERE status IN ('approved','invoiced','paid','closed','rejected','withdrawn','cancelled') AND NOT id = ANY(string_to_array($1,',')::uuid[]))))`, pendingRevs))

	// a new policy version with the new numbers; the old one is still there
	all, err := w.app.ListPolicies(w.ctx)
	require.NoError(t, err)
	require.Len(t, all, 2)
	require.True(t, all[0].Active)
	require.EqualValues(t, 5000_00, all[0].Config.COOThresholdUSDMinor)
	require.EqualValues(t, 2000_00, all[0].Config.TravelThresholdUSDMinor)
	require.EqualValues(t, 25000_00, all[0].Config.DelegateCapUSDMinor)

	// pending revisions are closed and the approved amount stands
	require.Equal(t, "0", w.text(`SELECT count(*)::text FROM requests WHERE status='revision_pending'`))
	require.Equal(t, approvedAmounts, w.text(`SELECT string_agg(current_revision_id::text, ',' ORDER BY id) FROM requests WHERE id = ANY(string_to_array($1,',')::uuid[]) AND status='approved'`, pendingRevs))

	// requests in review keep the policy they were submitted under
	require.Equal(t, inFlight, w.text(`SELECT string_agg(id::text||':'||policy_version, ',' ORDER BY id) FROM requests WHERE status IN ('submitted','in_review')`))

	// the open IT approval is now the COO's, and Daniel no longer holds the role
	require.Equal(t, "0", w.text(`SELECT count(*)::text FROM users WHERE 'it_approver'=ANY(roles)`))
	require.Equal(t, "0", w.text(`SELECT count(*)::text FROM approval_steps WHERE id = ANY(string_to_array($1,',')::uuid[]) AND approver_id=$2`, itSteps, w.ids["daniel.reyes"]))

	// the running cover of the person she picked survives
	require.Equal(t, "1", w.text(`SELECT count(*)::text FROM delegations WHERE revoked_at IS NULL AND delegator_id=$1 AND delegate_id=$2`, w.ids["nadia.frost"], w.ids["omar.haddad"]))

	// what the parked flag restricted stays restricted
	restricted := w.text(`SELECT string_agg(id::text, ',') FROM requests WHERE sensitive`)
	require.NotEmpty(t, restricted)
	for _, id := range splitIDs(restricted) {
		for _, who := range []string{"karim.saleh", "elena.petrova", "joseph.mwangi"} {
			_, err := w.app.GetRequest(w.ctx, w.user(who), id)
			w.mustProblem(err, "not_found")
		}
	}

	// work goes on: a new request locks November's month-end rate and routes under the new version
	d := w.raise("leila.haddad", "IT_HW", app_money("CDF", 100_000_00), nil)
	require.Equal(t, 2, *d.PolicyVersion)
	require.Equal(t, "2026-10", *d.Revision.FxMonth, "an October daily rate is October's month-end, never passed off as November's")
	require.Equal(t, []string{"line_manager:Emmanuel Kabila", "it:Nadia Frost"}, kinds(d))
	d = w.approve("emmanuel.kabila", d)
	d = w.approve("nadia.frost", d)
	require.Equal(t, "approved", d.Status)

	// running it again changes nothing
	once, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.NoError(t, w.app.ApplyUpgrades(w.ctx))
	twice, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.Equal(t, once.Checked, twice.Checked)
}

// every request that was in review at the upgrade can still be decided to the end
func TestUpgradeLeavesInFlightRequestsDecidable(t *testing.T) {
	w := v1Database(t)
	require.NoError(t, w.app.ApplyUpgrades(w.ctx))
	ids := splitIDs(w.text(`SELECT string_agg(id::text, ',' ORDER BY number) FROM requests WHERE status IN ('submitted','in_review')`))
	require.NotEmpty(t, ids)
	tom := w.user("tom.becker")
	for _, id := range ids {
		d, err := w.app.GetRequest(w.ctx, tom, id)
		require.NoError(t, err)
		for d.Status != "approved" {
			s := w.pending(d)
			u, err := w.app.UserByID(w.ctx, s.Approver.ID)
			require.NoError(t, err)
			d, err = w.app.Approve(w.ctx, u, s.ID, d.Version, app.ApproveInput{ConfirmHold: true})
			require.NoError(t, err, "%s: %s cannot decide", d.Number, u.Name)
		}
	}
	v, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
}

// the COO already approved as line manager: moving the IT step to her finishes the route, on the record
func TestUpgradeFinishesARouteTheCOOAlreadyApproved(t *testing.T) {
	w := v1Database(t)
	step := w.text(`SELECT s.id::text FROM approval_steps s JOIN requests r ON r.id=s.request_id AND r.current_revision_id=s.revision_id
WHERE s.kind='it' AND s.status IN ('pending','waiting') AND r.status IN ('submitted','in_review') LIMIT 1`)
	id := w.text(`SELECT request_id::text FROM approval_steps WHERE id=$1`, step)
	_, err := w.pool.Exec(w.ctx, `DELETE FROM approval_steps WHERE request_id=$1 AND id<>$2 AND kind<>'line_manager'`, id, step)
	require.NoError(t, err)
	_, err = w.pool.Exec(w.ctx, `UPDATE approval_steps SET approver_id=$2, status='approved', decided_by=$2, decided_at=now() WHERE request_id=$1 AND kind='line_manager'`, id, w.ids["nadia.frost"])
	require.NoError(t, err)
	_, err = w.pool.Exec(w.ctx, `UPDATE approval_steps SET status='pending', activated_at=now() WHERE id=$1`, step)
	require.NoError(t, err)

	require.NoError(t, w.app.ApplyUpgrades(w.ctx))
	require.Equal(t, "approved", w.text(`SELECT status FROM requests WHERE id=$1`, id))
	require.Equal(t, "1", w.text(`SELECT count(*)::text FROM audit_log WHERE request_id=$1 AND action='request.approved'`, id))
	require.Equal(t, "1", w.text(`SELECT count(*)::text FROM outbox WHERE subject=$1 AND published_at IS NULL AND type LIKE '%.request.approved.%'`, id))
	v, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
}

// the upgrade's entries have no person behind them; the keyed chain takes them as it takes any other
func TestUpgradeSystemEntriesVerifyInTheAuditChain(t *testing.T) {
	w := v1Database(t)
	before, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.NoError(t, w.app.ApplyUpgrades(w.ctx))
	require.NotEqual(t, "0", w.text(`SELECT count(*)::text FROM audit_log WHERE seq > $1 AND actor_id IS NULL AND chain_version=2 AND actor_label='System'`, before.Checked))
	require.Equal(t, "0", w.text(`SELECT count(*)::text FROM audit_log WHERE seq > $1 AND actor_id IS NOT NULL`, before.Checked))
	after, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, after.OK, after.Message)
}

// a version 1 instance still serving after the upgrade can leave a revision waiting; the next start closes it
func TestUpgradeClosesAPendingRevisionLeftByVersion1OnTheNextStart(t *testing.T) {
	w := v1Database(t)
	require.NoError(t, w.app.ApplyUpgrades(w.ctx))
	id := w.text(`SELECT id::text FROM requests WHERE status='approved' LIMIT 1`)
	_, err := w.pool.Exec(w.ctx, `UPDATE requests SET status='revision_pending' WHERE id=$1`, id)
	require.NoError(t, err)
	require.NoError(t, w.app.ApplyUpgrades(w.ctx))
	require.Equal(t, "approved", w.text(`SELECT status FROM requests WHERE id=$1`, id))
	v, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
}

// three covers in a chain: only the one that overlaps something kept is ended
func TestUpgradeEndsOnlyCoverThatReallyOverlaps(t *testing.T) {
	w := v1Database(t)
	_, err := w.pool.Exec(w.ctx, `DELETE FROM delegations`)
	require.NoError(t, err)
	add := func(from, to, created string) string {
		return w.text(`INSERT INTO delegations (delegator_id, delegate_id, starts_at, ends_at, created_by, created_at) VALUES ($1,$2,$3::timestamptz,$4::timestamptz,$1,$5::timestamptz) RETURNING id::text`,
			w.ids["nadia.frost"], w.ids["omar.haddad"], from, to, created)
	}
	oldest := add("2026-12-11", "2026-12-14", "2026-12-01")
	middle := add("2026-12-13", "2026-12-17", "2026-12-02")
	newest := add("2026-12-16", "2026-12-20", "2026-12-03")
	require.NoError(t, w.app.ApplyUpgrades(w.ctx))
	live := w.text(`SELECT string_agg(id::text, ',' ORDER BY starts_at) FROM delegations WHERE revoked_at IS NULL`)
	require.Equal(t, oldest+","+newest, live, "%s is the only one ended", middle)
}

// a rate from the month still running is never stored as an earlier month's
func TestUpgradeDoesNotPassOffACurrentMonthRateAsLastMonths(t *testing.T) {
	w := v1Database(t)
	_, err := w.pool.Exec(w.ctx, `UPDATE fx_rates SET as_of = '2026-12-05'`)
	require.NoError(t, err)
	require.NoError(t, w.app.ApplyUpgrades(w.ctx))
	require.Equal(t, "0", w.text(`SELECT count(*)::text FROM fx_rates WHERE as_of <> '2026-12-05'`))
}

func splitIDs(s string) []string { return strings.Split(s, ",") }
