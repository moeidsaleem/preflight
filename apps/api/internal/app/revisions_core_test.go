package app_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

func (w *world) reviseWith(who string, d app.RequestDetail, in app.RevisionInput) (app.RequestDetail, error) {
	return w.app.Revise(w.ctx, w.user(who), d.ID, d.Version, in)
}

func TestRevision_SmallIncreaseThatCrossesTheCOOLineNeedsTheCOO(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("lucas.mbeki", "PRO", 4800) // manager only, under 5,000
	d = w.revise("lucas.mbeki", d, 5280, "Courier fee (+10%)")
	require.Equal(t, "revision_pending", d.Status)
	require.Equal(t, "above_tolerance", d.PendingRevision.Kind, "crossing the threshold is not a Finance matter")
	s := w.pending(d)
	require.Equal(t, "coo", s.Kind)
	d = w.approve("nadia.frost", d)
	require.Equal(t, "approved", d.Status)
	require.EqualValues(t, 5280_00, d.Amount.Amount)
}

func TestRevision_FiveSmallIncreasesCannotPassWithoutApproval(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("lucas.mbeki", "PRO", 1000)
	d = w.revise("lucas.mbeki", d, 1100, "+10%")
	require.Equal(t, "pending_ack", d.PendingRevision.Status)
	d, err := w.app.Acknowledge(w.ctx, w.user("tom.becker"), d.ID, d.Version)
	require.NoError(t, err)
	// +21% on the amount the approvers approved: Finance alone cannot take it
	d = w.revise("lucas.mbeki", d, 1210, "+10% again")
	require.Equal(t, "above_tolerance", d.PendingRevision.Kind)
	require.Equal(t, "pending_approval", d.PendingRevision.Status)
	require.EqualValues(t, 1100_00, d.Amount.Amount)
	_, err = w.app.Acknowledge(w.ctx, w.user("tom.becker"), d.ID, d.Version)
	require.Error(t, err)
	d = w.approve("emmanuel.kabila", d)
	require.Equal(t, "approved", d.Status)
	require.EqualValues(t, 1210_00, d.Amount.Amount)
	// the approvers approved 1,210; the next small step is measured from there
	d = w.revise("lucas.mbeki", d, 1300, "+7%")
	require.Equal(t, "within_tolerance", d.PendingRevision.Kind)
}

func TestRevision_DecreaseWithOtherEditsIsReApproved(t *testing.T) {
	w := newWorld(t)
	desc := "Annual support, twelve months"
	d := w.raise("lucas.mbeki", "PRO", usd(1000), func(in *app.RequestInput) { in.TermMonths = 12; in.AmountIsPerMonth = true; in.Description = desc })
	for d.Status != "approved" {
		d = w.approve(w.handleOf(w.pending(d).Approver.ID), d)
	}
	// 1,000 x 12 -> 500 x 24: same total, double the contract length
	out, err := w.reviseWith("lucas.mbeki", d, app.RevisionInput{Amount: usd(500), TermMonths: 24, ChangeReason: "Longer term for a lower price"})
	require.NoError(t, err)
	require.Equal(t, "revision_pending", out.Status)
	require.Equal(t, "above_tolerance", out.PendingRevision.Kind)
	require.EqualValues(t, 1000_00, out.Amount.Amount, "the approved terms hold until someone approves the change")

	// a cheaper price with a different description is not a silent decrease either
	d2 := w.approvedAt("lucas.mbeki", "PRO", 1000)
	newDesc := "Something else entirely"
	out, err = w.reviseWith("lucas.mbeki", d2, app.RevisionInput{Amount: usd(900), TermMonths: 1, ChangeReason: "Cheaper", Description: &newDesc})
	require.NoError(t, err)
	require.Equal(t, "revision_pending", out.Status)

	// a plain decrease still goes straight through
	d3 := w.approvedAt("lucas.mbeki", "PRO", 1000)
	out = w.revise("lucas.mbeki", d3, 900, "Discount")
	require.Equal(t, "approved", out.Status)
}


func TestPaidAmountAboveToleranceNeedsAnAcknowledgedReason(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("sofia.marin", "PRO", 3000)
	tom := w.user("tom.becker")
	_, err := w.app.MarkPaid(w.ctx, tom, d.ID, d.Version, app.PaymentInput{InvoiceRef: "INV-9", PaidAmount: usd(9000)})
	w.mustProblem(err, "paid_exceeds_approved")
	_, err = w.app.MarkPaid(w.ctx, tom, d.ID, d.Version, app.PaymentInput{InvoiceRef: "INV-9", PaidAmount: usd(9000), AcknowledgeVariance: true})
	w.mustProblem(err, "paid_exceeds_approved")
	out, err := w.app.MarkPaid(w.ctx, tom, d.ID, d.Version, app.PaymentInput{InvoiceRef: "INV-9", PaidAmount: usd(9000), AcknowledgeVariance: true, VarianceReason: "Customs duty added by the carrier"})
	require.NoError(t, err)
	require.Equal(t, "paid", out.Status)
}
