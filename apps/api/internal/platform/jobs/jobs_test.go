package jobs_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/jobs"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/outbox"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
)

func TestMain(m *testing.M) {
	c := m.Run()
	dbtest.Terminate()
	os.Exit(c)
}

var t0 = time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)

type fixture struct {
	esc  *jobs.Escalator
	clk  *clock.Fake
	org  testkit.Org
	aud  *testkit.RecAudit
	step string
	req  testkit.Req
	pool interface{}
}

// stepFor makes a request from requester to approver with a pending step activated at t0.
func newFixture(t *testing.T, requester, approver func(o testkit.Org) string) (*fixture, func() []map[string]any) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	clk := clock.NewFake(t0)
	aud := &testkit.RecAudit{}
	req := testkit.NewRequest(t, pool, org, requester(org), org.CatIT, "in_review", 100000, "USD", 1, false)
	step := testkit.AddStep(t, pool, req, 1, "it", approver(org), "pending", t0)
	f := &fixture{esc: &jobs.Escalator{Pool: pool, Clock: clk, Events: outbox.Writer{Clock: clk}, Audit: aud}, clk: clk, org: org, aud: aud, step: step, req: req}
	f.pool = pool
	return f, func() []map[string]any { return testkit.OutboxPayloads(t, pool, cloudevent.ApprovalOverdue) }
}

func TestEscalationLadderTiming(t *testing.T) {
	f, overdue := newFixture(t, func(o testkit.Org) string { return o.Leila }, func(o testkit.Org) string { return o.Mia })
	ctx := context.Background()
	run := func() jobs.Result { r, err := f.esc.Run(ctx, ""); require.NoError(t, err); return r }

	f.clk.Advance(23*time.Hour + 59*time.Minute)
	require.Equal(t, jobs.Result{}, run(), "no reminder before 24h")

	f.clk.Advance(time.Minute) // 24h
	require.Equal(t, jobs.Result{Reminded: 1}, run())
	require.Equal(t, jobs.Result{}, run(), "reminder fires once")
	evs := overdue()
	require.Len(t, evs, 1)
	require.Equal(t, "reminder", evs[0]["stage"])
	require.Equal(t, f.org.Mia, evs[0]["approver_id"])

	f.clk.Advance(23*time.Hour + 59*time.Minute) // 47h59
	require.Equal(t, jobs.Result{}, run())

	f.clk.Advance(time.Minute) // 48h: manager of the approver
	require.Equal(t, jobs.Result{Escalated: 1}, run())
	evs = overdue()
	require.Len(t, evs, 2)
	require.Equal(t, "escalation", evs[1]["stage"])
	require.Equal(t, f.org.Priya, evs[1]["escalate_to"], "Mia's manager")
	require.EqualValues(t, 2, evs[1]["level"])

	f.clk.Advance(24 * time.Hour) // 72h: COO
	require.Equal(t, jobs.Result{ToCOO: 1}, run())
	evs = overdue()
	require.Len(t, evs, 3)
	require.Equal(t, f.org.Nadia, evs[2]["escalate_to"])
	require.Equal(t, jobs.Result{}, run(), "ladder ends at the COO")

	require.Equal(t, []string{"approval.reminded", "approval.escalated", "approval.escalated"}, f.aud.Actions())
	require.Equal(t, 1, testkit.Count(t, f.esc.Pool, `SELECT count(*) FROM approval_steps WHERE id=$1 AND reminded_at IS NOT NULL AND escalated_to=$2`, f.step, f.org.Nadia))
}

func TestDecidedStepIsNeverEscalated(t *testing.T) {
	f, overdue := newFixture(t, func(o testkit.Org) string { return o.Leila }, func(o testkit.Org) string { return o.Mia })
	testkit.Exec(t, f.esc.Pool, `UPDATE approval_steps SET status='approved' WHERE id=$1`, f.step)
	f.clk.Advance(100 * time.Hour)
	r, err := f.esc.Run(context.Background(), "")
	require.NoError(t, err)
	require.Equal(t, jobs.Result{}, r)
	require.Empty(t, overdue())
}

func TestEscalationPrefersActiveDelegateOverManager(t *testing.T) {
	f, overdue := newFixture(t, func(o testkit.Org) string { return o.Leila }, func(o testkit.Org) string { return o.Mia })
	testkit.Exec(t, f.esc.Pool, `INSERT INTO delegations (delegator_id, delegate_id, starts_at, ends_at, created_by) VALUES ($1,$2,$3,$4,$1)`, f.org.Mia, f.org.Omar, t0.Add(-time.Hour), t0.Add(10*24*time.Hour))
	f.clk.Advance(48 * time.Hour)
	_, err := f.esc.Run(context.Background(), "")
	require.NoError(t, err)
	evs := overdue()
	require.Equal(t, f.org.Omar, evs[len(evs)-1]["escalate_to"], "the delegate, not the manager")
}

func TestEscalationNeverTargetsTheRequester(t *testing.T) {
	// Priya requests, Mia approves, Mia's manager is Priya: the manager is the requester, so the COO is asked instead.
	f, overdue := newFixture(t, func(o testkit.Org) string { return o.Priya }, func(o testkit.Org) string { return o.Mia })
	f.clk.Advance(48 * time.Hour)
	_, err := f.esc.Run(context.Background(), "")
	require.NoError(t, err)
	evs := overdue()
	require.Equal(t, f.org.Nadia, evs[len(evs)-1]["escalate_to"])
}

func TestMissedLevelsAreSkippedSilentlyAfterDowntime(t *testing.T) {
	f, overdue := newFixture(t, func(o testkit.Org) string { return o.Leila }, func(o testkit.Org) string { return o.Mia })
	f.clk.Advance(5 * 24 * time.Hour) // the job was down; everything is overdue at once
	r, err := f.esc.Run(context.Background(), "")
	require.NoError(t, err)
	require.Equal(t, jobs.Result{ToCOO: 1}, r, "one notification, to the highest level")
	require.Len(t, overdue(), 1)
	require.Equal(t, 3, testkit.Count(t, f.esc.Pool, `SELECT count(*) FROM step_escalations WHERE step_id=$1`, f.step), "lower levels recorded as passed")
	r, _ = f.esc.Run(context.Background(), "")
	require.Equal(t, jobs.Result{}, r)
}

func TestSLAComesFromThePolicyVersionOnTheRequest(t *testing.T) {
	f, overdue := newFixture(t, func(o testkit.Org) string { return o.Leila }, func(o testkit.Org) string { return o.Mia })
	testkit.Exec(t, f.esc.Pool, `INSERT INTO policies (version, config) VALUES (2, '{"reminder_hours":4,"escalation_hours":8}')`)
	testkit.Exec(t, f.esc.Pool, `UPDATE requests SET policy_version = 2 WHERE id=$1`, f.req.ID)
	f.clk.Advance(4 * time.Hour)
	r, err := f.esc.Run(context.Background(), "")
	require.NoError(t, err)
	require.Equal(t, jobs.Result{Reminded: 1}, r)
	f.clk.Advance(4 * time.Hour)
	r, _ = f.esc.Run(context.Background(), "")
	require.Equal(t, jobs.Result{Escalated: 1}, r)
	require.Len(t, overdue(), 2)
}

func TestSingleStepCheckForDelayedJob(t *testing.T) {
	f, _ := newFixture(t, func(o testkit.Org) string { return o.Leila }, func(o testkit.Org) string { return o.Mia })
	other := testkit.NewRequest(t, f.esc.Pool, f.org, f.org.Leila, f.org.CatIT, "in_review", 1000, "USD", 1, false)
	testkit.AddStep(t, f.esc.Pool, other, 1, "it", f.org.Daniel, "pending", t0)
	f.clk.Advance(25 * time.Hour)
	r, err := f.esc.Run(context.Background(), f.step)
	require.NoError(t, err)
	require.Equal(t, jobs.Result{Reminded: 1}, r, "only the named step")
}

func TestRenewalCreatesDraftBeforeRenewalDateOnce(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	clk := clock.NewFake(t0)
	aud := &testkit.RecAudit{}
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "approved", 1200000, "USD", 12, false)
	testkit.Exec(t, pool, `UPDATE requests SET recurring=true, renewal_date=$2 WHERE id=$1`, req.ID, "2027-01-20")
	rn := &jobs.Renewer{Pool: pool, Clock: clk, Events: outbox.Writer{Clock: clk}, Audit: aud}

	ids, err := rn.Run(context.Background())
	require.NoError(t, err)
	require.Empty(t, ids, "43 days out: too early")

	clk.Set(time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)) // 26 days before 20 Jan: inside the 30-day lead
	ids, err = rn.Run(context.Background())
	require.NoError(t, err)
	require.Len(t, ids, 1)
	var status, title, renews string
	var next time.Time
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT r.status, v.title, r.renews_request_id::text, r.renewal_date FROM requests r JOIN request_revisions v ON v.id=r.current_revision_id WHERE r.id=$1`, ids[0]).Scan(&status, &title, &renews, &next))
	require.Equal(t, "draft", status)
	require.Equal(t, "Renewal: Kolwezi Starlink backhaul", title)
	require.Equal(t, req.ID, renews)
	require.Equal(t, "2028-01-20", next.Format("2006-01-02"), "next term runs 12 months on")
	require.Equal(t, []string{"com.orvane.preflight.request.renewal_created.v1"}, testkit.OutboxTypes(t, pool))
	require.Equal(t, []string{"request.renewal_created"}, aud.Actions())

	ids, err = rn.Run(context.Background())
	require.NoError(t, err)
	require.Empty(t, ids, "one renewal per request")
}

func TestDelegationExpiryAnnouncesOnceAndSkipsRevoked(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	clk := clock.NewFake(t0)
	aud := &testkit.RecAudit{}
	testkit.Exec(t, pool, `INSERT INTO delegations (delegator_id, delegate_id, starts_at, ends_at, created_by, reason) VALUES ($1,$2,$3,$4,$1,'away')`, org.Nadia, org.Omar, t0.Add(-72*time.Hour), t0.Add(2*time.Hour))
	testkit.Exec(t, pool, `INSERT INTO delegations (delegator_id, delegate_id, starts_at, ends_at, created_by, revoked_at) VALUES ($1,$2,$3,$4,$1,$3)`, org.Nadia, org.Priya, t0.Add(-72*time.Hour), t0.Add(-1*time.Hour))
	d := &jobs.DelegationExpiry{Pool: pool, Clock: clk, Events: outbox.Writer{Clock: clk}, Audit: aud}

	n, err := d.Run(context.Background())
	require.NoError(t, err)
	require.Zero(t, n, "still running at t0")
	clk.Advance(3 * time.Hour)
	n, err = d.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, n)
	n, _ = d.Run(context.Background())
	require.Zero(t, n, "announced once")
	require.Equal(t, []string{"delegation.ended"}, aud.Actions())
	ev := testkit.OutboxPayloads(t, pool, cloudevent.DelegationEnded)
	require.Len(t, ev, 1)
	require.Equal(t, org.Omar, ev[0]["delegate_id"])
}

func TestCleanupRemovesExpiredTokensAndKeys(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	clk := clock.NewFake(t0)
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100, "USD", 1, false)
	step := testkit.AddStep(t, pool, req, 1, "it", org.Daniel, "pending", t0)
	ins := `INSERT INTO action_tokens (token_hash, request_id, step_id, revision_id, user_id, intent, expires_at, used_at) VALUES ($1,$2,$3,$4,$5,'open',$6,$7)`
	testkit.Exec(t, pool, ins, "fresh", req.ID, step, req.RevisionID, org.Daniel, t0.Add(24*time.Hour), nil)
	testkit.Exec(t, pool, ins, "expired", req.ID, step, req.RevisionID, org.Daniel, t0.Add(-48*time.Hour), nil)
	testkit.Exec(t, pool, ins, "used-old", req.ID, step, req.RevisionID, org.Daniel, t0.Add(24*time.Hour), t0.Add(-10*24*time.Hour))
	testkit.Exec(t, pool, `INSERT INTO idempotency_keys (key, actor_id, route, request_hash, expires_at) VALUES (gen_random_uuid(), $1, 'x', 'h', $2)`, org.Daniel, t0.Add(-time.Hour))
	testkit.Exec(t, pool, `INSERT INTO idempotency_keys (key, actor_id, route, request_hash, expires_at) VALUES (gen_random_uuid(), $1, 'x', 'h', $2)`, org.Daniel, t0.Add(time.Hour))
	res, err := (&jobs.Cleanup{Pool: pool, Clock: clk}).Run(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 2, res.Tokens)
	require.EqualValues(t, 1, res.IdempotencyKeys)
	require.Equal(t, 1, testkit.Count(t, pool, `SELECT count(*) FROM action_tokens`))
}

// River end to end: the real client runs the periodic sweep against Postgres and escalates an overdue step.
func TestRiverSweepEscalatesOverdueStep(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	require.NoError(t, jobs.Migrate(context.Background(), pool))
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100000, "USD", 1, false)
	testkit.AddStep(t, pool, req, 1, "it", org.Mia, "pending", time.Now().Add(-30*time.Hour))
	suite := &jobs.Suite{Pool: pool, SweepEvery: 200 * time.Millisecond,
		Escalator:  &jobs.Escalator{Pool: pool, Events: outbox.Writer{}},
		Renewer:    &jobs.Renewer{Pool: pool, Events: outbox.Writer{}},
		Delegation: &jobs.DelegationExpiry{Pool: pool, Events: outbox.Writer{}},
		Cleanup:    &jobs.Cleanup{Pool: pool}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, suite.Start(ctx))
	defer func() { _ = suite.Stop(context.Background()) }()
	require.Eventually(t, func() bool {
		return testkit.Count(t, pool, `SELECT count(*) FROM outbox WHERE type=$1`, cloudevent.ApprovalOverdue) == 1
	}, 15*time.Second, 100*time.Millisecond, "River periodic sweep sent the reminder")

	// delayed jobs are scheduled on activation and de-duplicated
	step2 := testkit.AddStep(t, pool, req, 2, "coo", org.Nadia, "waiting", time.Time{})
	require.NoError(t, suite.ScheduleStep(ctx, step2, time.Now(), jobs.SLA{ReminderHours: jobs.Unset, EscalationHours: jobs.Unset, COOHours: jobs.Unset}))
	require.NoError(t, suite.ScheduleStep(ctx, step2, time.Now(), jobs.SLA{ReminderHours: jobs.Unset, EscalationHours: jobs.Unset, COOHours: jobs.Unset}))
	require.Equal(t, 3, testkit.Count(t, pool, `SELECT count(*) FROM river_job WHERE kind='preflight.escalation_check' AND args->>'step_id'=$1`, step2))
}

func TestZeroHourSLAFiresReminderThenEscalationImmediately(t *testing.T) {
	f, overdue := newFixture(t, func(o testkit.Org) string { return o.Leila }, func(o testkit.Org) string { return o.Mia })
	testkit.Exec(t, f.esc.Pool, `INSERT INTO policies (version, config) VALUES (2, '{"reminder_hours":0,"escalation_hours":0}')`)
	testkit.Exec(t, f.esc.Pool, `UPDATE requests SET policy_version = 2 WHERE id=$1`, f.req.ID)
	r, err := f.esc.Run(context.Background(), "")
	require.NoError(t, err)
	require.Equal(t, jobs.Result{Reminded: 1, Escalated: 1}, r, "both fire in the first run, in order")
	evs := overdue()
	require.Len(t, evs, 2)
	require.Equal(t, "reminder", evs[0]["stage"])
	require.Equal(t, "escalation", evs[1]["stage"])
	require.Equal(t, f.org.Priya, evs[1]["escalate_to"])
}
