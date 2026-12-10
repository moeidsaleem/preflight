package app_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

// What someone covering may read of a restricted request: (a) only one waiting on the person they cover, (b) only
// while the cover window is open, (c) every such read on the audit log as "on behalf of".
// Thandi covers for Nadia and has no other claim on Noor's request.

const restrictedTitle = "Separation advice"

func (w *world) restrictedRequest() app.RequestDetail {
	w.t.Helper()
	return w.raise("noor.siddiqui", "PRO", usd(6000), func(in *app.RequestInput) { in.Sensitive, in.Title = true, restrictedTitle })
}

func (w *world) canRead(who, id string) bool {
	w.t.Helper()
	_, err := w.app.GetRequest(w.ctx, w.user(who), id)
	if err != nil {
		w.mustProblem(err, "not_found")
	}
	return err == nil
}

func (w *world) listed(who, id string, f app.ListFilter) bool {
	w.t.Helper()
	f.Limit = 100
	p, err := w.app.ListRequests(w.ctx, w.user(who), f)
	require.NoError(w.t, err)
	for _, r := range p.Items {
		if r.ID == id {
			return true
		}
	}
	return false
}

// coverReads counts the audit rows saying `who` read the request on behalf of Nadia.
func (w *world) coverReads(who, id string) int {
	w.t.Helper()
	var n int
	require.NoError(w.t, w.pool.QueryRow(w.ctx, `SELECT count(*) FROM audit_log WHERE action='request.read_on_behalf' AND request_id=$1 AND actor_id=$2 AND on_behalf_of=$3`,
		id, w.ids[who], w.ids["nadia.frost"]).Scan(&n))
	return n
}

func TestCoverA_OnlyRequestsWaitingOnThePersonCovered(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "thandi.nkosi")
	d := w.restrictedRequest()
	require.False(t, w.canRead("thandi.nkosi", d.ID), "still with the line manager: not yet waiting on Nadia")
	require.False(t, w.listed("thandi.nkosi", d.ID, app.ListFilter{}))

	d = w.approve("fatima.alzaabi", d)
	require.True(t, w.canRead("thandi.nkosi", d.ID), "now it waits on Nadia")
	require.True(t, w.listed("thandi.nkosi", d.ID, app.ListFilter{Scope: "waiting_for_me"}))

	d = w.approve("nadia.frost", d)
	require.False(t, w.canRead("thandi.nkosi", d.ID), "decided: nothing is waiting any more")
	require.False(t, w.listed("thandi.nkosi", d.ID, app.ListFilter{}))
}

func TestCoverA_NotThroughTotalsReferencesOrTheAuditLog(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "karim.saleh") // an administrator: has the audit log and every unrestricted request
	d := w.approve("fatima.alzaabi", w.restrictedRequest())
	sum, err := w.app.DashboardSummary(w.ctx, w.user("karim.saleh"), nil, nil, "category")
	require.NoError(t, err)
	require.Zero(t, sum.Totals.RequestCount, "totals are not a way in")
	page, err := w.app.SearchAudit(w.ctx, w.user("karim.saleh"), app.AuditFilter{RequestID: d.ID})
	require.NoError(t, err)
	require.NotEmpty(t, page.Items)
	for _, e := range page.Items {
		require.NotContains(t, e.Summary+string(e.Data), restrictedTitle)
		require.JSONEq(t, `{"redacted":true}`, string(e.Data))
	}
}

func TestCoverB_OnlyWhileTheWindowIsOpen(t *testing.T) {
	w := newWorld(t)
	d := w.approve("fatima.alzaabi", w.restrictedRequest())
	_, err := w.app.CreateDelegation(w.ctx, w.user("nadia.frost"), app.DelegationInput{DelegateID: w.ids["thandi.nkosi"], StartsAt: start.Add(24 * time.Hour), EndsAt: start.Add(72 * time.Hour)})
	require.NoError(t, err)
	require.False(t, w.canRead("thandi.nkosi", d.ID), "before the window")
	w.clk.Set(start.Add(25 * time.Hour))
	require.True(t, w.canRead("thandi.nkosi", d.ID))
	// the reminder ladder hands an overdue step to the delegate; that must not outlive the cover
	_, err = w.pool.Exec(w.ctx, `UPDATE approval_steps SET escalated_to=$2, escalated_at=now() WHERE request_id=$1 AND status='pending'`, d.ID, w.ids["thandi.nkosi"])
	require.NoError(t, err)
	w.clk.Set(start.Add(73 * time.Hour))
	require.False(t, w.canRead("thandi.nkosi", d.ID), "after the window, escalation or not")
	require.False(t, w.listed("thandi.nkosi", d.ID, app.ListFilter{}))
}

func TestCoverB_RevokedCoverReadsNothing(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "thandi.nkosi")
	d := w.approve("fatima.alzaabi", w.restrictedRequest())
	list, err := w.app.ListDelegations(w.ctx, w.user("nadia.frost"))
	require.NoError(t, err)
	require.NoError(t, w.app.RevokeDelegation(w.ctx, w.user("nadia.frost"), list[0].ID))
	require.False(t, w.canRead("thandi.nkosi", d.ID))
}

func TestCoverC_EveryReadIsOnTheRecordAsOnBehalfOf(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "thandi.nkosi")
	d := w.approve("fatima.alzaabi", w.restrictedRequest())
	var att string
	require.NoError(t, w.pool.QueryRow(w.ctx, `INSERT INTO attachments (request_id, kind, filename, content_type, size_bytes, sha256, storage_key, uploaded_by)
VALUES ($1,'quote','q.pdf','application/pdf',1,'x','none',$2) RETURNING id::text`, d.ID, w.ids["noor.siddiqui"]).Scan(&att))
	thandi := w.user("thandi.nkosi")
	want := 0
	read := func(name string, fn func() error) {
		require.NoError(t, fn(), name)
		want++
		require.Equal(t, want, w.coverReads("thandi.nkosi", d.ID), name)
	}
	read("detail", func() error { _, err := w.app.GetRequest(w.ctx, thandi, d.ID); return err })
	read("detail again", func() error { _, err := w.app.GetRequest(w.ctx, thandi, d.ID); return err })
	read("list", func() error { _, err := w.app.ListRequests(w.ctx, thandi, app.ListFilter{}); return err })
	read("approval cards", func() error { _, err := w.app.ListApprovals(w.ctx, thandi, "pending"); return err })
	read("attachment", func() error { _, err := w.app.GetAttachment(w.ctx, thandi, att); return err })
	read("diff", func() error { _, err := w.app.DiffRevisions(w.ctx, thandi, d.ID, 1, 1); return err })
	read("route preview", func() error { _, err := w.app.PreviewRoute(w.ctx, thandi, d.ID); return err })

	// people with their own right to it add nothing
	for _, who := range []string{"nadia.frost", "tom.becker", "noor.siddiqui", "fatima.alzaabi"} {
		require.True(t, w.canRead(who, d.ID))
		require.Zero(t, w.coverReads(who, d.ID), who)
	}
	open := w.onlyCOOStep("hassan.idris", 6000)
	require.True(t, w.canRead("thandi.nkosi", open.ID))
	require.Equal(t, 1, w.coverReads("thandi.nkosi", open.ID), "an unrestricted read by cover is recorded too")
	v, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
}

func TestCover_DecidingARestrictedRequestAnswersWithoutItsContent(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "thandi.nkosi")
	d := w.approve("fatima.alzaabi", w.restrictedRequest())
	view, err := w.app.GetRequest(w.ctx, w.user("thandi.nkosi"), d.ID)
	require.NoError(t, err)
	out, err := w.app.Approve(w.ctx, w.user("thandi.nkosi"), w.pending(view).ID, view.Version, app.ApproveInput{ConfirmHold: true})
	require.NoError(t, err, "the decision went through, so the answer must not be an error")
	require.Equal(t, "approved", out.Status)
	require.Equal(t, d.Number, out.Number)
	require.NotContains(t, out.Title+out.Revision.Title+out.Description, restrictedTitle)
	require.Zero(t, out.TotalUSDMinor)
	require.Empty(t, out.Revisions)
	require.Empty(t, out.Timeline)
	require.False(t, w.canRead("thandi.nkosi", d.ID))
}
