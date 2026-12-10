package app_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

func TestMain(m *testing.M) {
	code := m.Run()
	dbteardown()
	_ = code
}

func TestPriya_COONotAskedTwice(t *testing.T) {
	w := newWorld(t)
	d := w.raise("priya.nair", "PRO", usd(12000), nil)
	require.Equal(t, "submitted", d.Status)
	require.Len(t, d.Steps, 2)
	require.Equal(t, "nadia.frost", w.handleOf(d.Steps[0].Approver.ID))
	require.Equal(t, "skipped", d.Steps[1].Status)
	require.Equal(t, 2, d.Rail.Total)
	require.Equal(t, 1, d.Rail.Done, "the skipped step counts as covered")
	d = w.approve("nadia.frost", d)
	require.Equal(t, "approved", d.Status, "Nadia approves once and both steps are done")
	require.Equal(t, 2, d.Rail.Done)
	require.NotNil(t, d.ApprovedAt)
}

func TestLeila_ITRequestInCongoleseFrancs(t *testing.T) {
	w := newWorld(t)
	d := w.raise("leila.haddad", "IT_HW", app_money("CDF", 2_000_000_000), func(in *app.RequestInput) { in.Title = "Ruggedised laptops for the Lubumbashi lab" })
	require.Equal(t, int64(700_000), d.TotalUSDMinor, "CDF 20,000,000 at 0.00035 is USD 7,000")
	require.Equal(t, "0.0003500000", d.Revision.FxRate)
	require.Equal(t, []string{"line_manager:Emmanuel Kabila", "it:Nadia Frost"}, kinds(d), "manager, then the COO once for IT and for 7,000")
	d = w.approve("emmanuel.kabila", d)
	require.Equal(t, "in_review", d.Status)
	d = w.approve("nadia.frost", d)
	require.Equal(t, "approved", d.Status)
	for _, s := range d.Steps {
		require.Contains(t, []string{"approved", "skipped"}, s.Status)
	}
}

func TestSelfApprovalAndStrangersAreBlocked(t *testing.T) {
	w := newWorld(t)
	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	s := w.pending(d)
	_, err := w.app.Approve(w.ctx, w.user("lucas.mbeki"), s.ID, d.Version, app.ApproveInput{})
	w.mustProblem(err, "self_approval")
	_, err = w.app.Approve(w.ctx, w.user("hassan.idris"), s.ID, d.Version, app.ApproveInput{})
	w.mustProblem(err, "not_approver")
}

func TestRejectNeedsAReason(t *testing.T) {
	w := newWorld(t)
	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	s := w.pending(d)
	_, err := w.app.Reject(w.ctx, w.user("emmanuel.kabila"), s.ID, d.Version, app.RejectInput{Reason: " "})
	w.mustProblem(err, "reason_required")
	out, err := w.app.Reject(w.ctx, w.user("emmanuel.kabila"), s.ID, d.Version, app.RejectInput{Reason: "Over budget this quarter"})
	require.NoError(t, err)
	require.Equal(t, "rejected", out.Status)
	require.NotNil(t, out.RejectionReason)
	// the requester sees it
	got, err := w.app.GetRequest(w.ctx, w.user("lucas.mbeki"), d.ID)
	require.NoError(t, err)
	require.Equal(t, "Over budget this quarter", *got.RejectionReason)
}

func TestStaleVersionIsRefused(t *testing.T) {
	w := newWorld(t)
	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	s := w.pending(d)
	_, err := w.app.Approve(w.ctx, w.user("emmanuel.kabila"), s.ID, d.Version-1, app.ApproveInput{})
	w.mustProblem(err, "stale_version")
	_, err = w.app.Approve(w.ctx, w.user("emmanuel.kabila"), s.ID, d.Version, app.ApproveInput{RevisionHash: "deadbeef"})
	w.mustProblem(err, "stale_revision")
}
