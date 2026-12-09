package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/offboard"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
)

func (w *world) deprovision(handle string) offboard.Result {
	w.t.Helper()
	tx, err := w.pool.Begin(w.ctx)
	require.NoError(w.t, err)
	res, err := (&offboard.Offboarder{Pool: w.pool, Audit: &testkit.RecAudit{}}).Deprovision(w.ctx, tx, w.ids[handle])
	require.NoError(w.t, err)
	require.NoError(w.t, tx.Commit(w.ctx))
	return res
}

// The whole leaver flow with the real app: the new owner can see and act on what the leaver raised, sensitive or not,
// and a stranger still cannot.
func TestLeaver_NewOwnerCanSeeAndActOnTheLeaversRequests(t *testing.T) {
	w := newWorld(t)
	emmanuel, daniel := w.user("emmanuel.kabila"), w.user("daniel.reyes")

	draft, err := w.app.CreateRequest(w.ctx, w.user("lucas.mbeki"), app.RequestInput{Title: "Draft left behind", CategoryID: w.cats["PRO"], Amount: usd(300), TermMonths: 1})
	require.NoError(t, err)
	sens := w.raise("lucas.mbeki", "PRO", usd(4000), func(in *app.RequestInput) { in.Sensitive = true })
	sens = w.approve("emmanuel.kabila", sens)
	require.Equal(t, "approved", sens.Status)
	// make the line manager a stranger to the sensitive request so only ownership connects them to it afterwards
	_, err = w.pool.Exec(w.ctx, `UPDATE approval_steps SET approver_id=$2 WHERE request_id=$1`, sens.ID, w.ids["amara.okafor"])
	require.NoError(t, err)
	pending := w.raise("lucas.mbeki", "PRO", usd(900), nil)

	// before: Emmanuel cannot open the draft or the sensitive request
	_, err = w.app.GetRequest(w.ctx, emmanuel, draft.ID)
	require.Error(t, err)
	_, err = w.app.GetRequest(w.ctx, emmanuel, sens.ID)
	require.Error(t, err)

	res := w.deprovision("lucas.mbeki")
	require.Equal(t, w.ids["emmanuel.kabila"], res.SuccessorID)
	require.Equal(t, 3, res.HandedReqs)

	// the owner sees them all, the sensitive one included, and the stranger still does not
	for _, id := range []string{draft.ID, sens.ID, pending.ID} {
		_, err = w.app.GetRequest(w.ctx, emmanuel, id)
		require.NoError(t, err, id)
	}
	_, err = w.app.GetRequest(w.ctx, daniel, sens.ID)
	require.Error(t, err, "sensitive stays hidden from everyone else")
	require.Len(t, mustList(t, w, emmanuel, "mine"), 3)

	// the owner can act as the requester
	d, err := w.app.GetRequest(w.ctx, emmanuel, draft.ID)
	require.NoError(t, err)
	require.True(t, d.Permissions.CanEdit)
	_, err = w.app.Withdraw(w.ctx, emmanuel, pending.ID, mustVersion(t, w, emmanuel, pending.ID), "Raised by someone who has left")
	require.NoError(t, err)
	cur, err := w.app.GetRequest(w.ctx, emmanuel, sens.ID)
	require.NoError(t, err)
	out, err := w.app.Revise(w.ctx, emmanuel, sens.ID, cur.Version, app.RevisionInput{Amount: usd(3800), TermMonths: 1, ChangeReason: "Supplier discount"})
	require.NoError(t, err)
	require.EqualValues(t, 3800_00, out.Amount.Amount)

	// a stranger cannot
	_, err = w.app.Withdraw(w.ctx, daniel, draft.ID, d.Version, "no")
	require.Error(t, err)
	_, err = w.app.Revise(w.ctx, daniel, sens.ID, out.Version, app.RevisionInput{Amount: usd(3000), TermMonths: 1, ChangeReason: "nope"})
	require.Error(t, err)

	// the owner is not the payer: Finance pays and closes as usual
	tom := w.user("tom.becker")
	paid, err := w.app.MarkPaid(w.ctx, tom, sens.ID, out.Version, app.PaymentInput{InvoiceRef: "INV-L", PaidAmount: usd(3800)})
	require.NoError(t, err)
	require.Equal(t, "paid", paid.Status)
}

func mustVersion(t *testing.T, w *world, u app.User, id string) int {
	d, err := w.app.GetRequest(context.Background(), u, id)
	require.NoError(t, err)
	return d.Version
}

// C11: the leaver was the escalation target on a step, and the new approver already holds the next step.
func TestLeaver_EscalationTargetAndNoDoubleApproval(t *testing.T) {
	w := newWorld(t)
	// Emmanuel's manager is Priya; a 12,000 request from Emmanuel goes Priya, then the COO (Nadia, Priya's manager).
	d := w.raise("emmanuel.kabila", "PRO", usd(12000), nil)
	require.Equal(t, w.ids["priya.nair"], w.pending(d).Approver.ID)
	// Omar was the escalation target on Priya's step
	_, err := w.pool.Exec(w.ctx, `UPDATE approval_steps SET escalated_to=$2 WHERE id=$1`, w.pending(d).ID, w.ids["omar.haddad"])
	require.NoError(t, err)
	w.deprovision("omar.haddad")
	var esc *string
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT escalated_to::text FROM approval_steps WHERE id=$1`, w.pending(d).ID).Scan(&esc))
	require.NotNil(t, esc)
	require.Equal(t, w.ids["nadia.frost"], *esc, "the escalation goes to Omar's manager")

	// Priya leaves: her step moves to Nadia, who already holds the COO step. She approves once.
	w.deprovision("priya.nair")
	d, err = w.app.GetRequest(w.ctx, w.user("nadia.frost"), d.ID)
	require.NoError(t, err)
	s := w.pending(d)
	require.Equal(t, w.ids["nadia.frost"], s.Approver.ID)
	require.Len(t, s.CoversStepIDs, 1)
	d = w.approve("nadia.frost", d)
	require.Equal(t, "approved", d.Status, "one approval is enough")
}
