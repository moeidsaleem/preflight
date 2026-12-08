package app_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/access"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/policy"
)

func (w *world) approvedAt(who, cat string, amount int64) app.RequestDetail {
	d := w.raise(who, cat, usd(amount), nil)
	for d.Status != "approved" {
		s := w.pending(d)
		d = w.approve(w.handleOf(s.Approver.ID), d)
	}
	return d
}

func (w *world) revise(who string, d app.RequestDetail, amount int64, reason string) app.RequestDetail {
	w.t.Helper()
	out, err := w.app.Revise(w.ctx, w.user(who), d.ID, d.Version, app.RevisionInput{Amount: usd(amount), TermMonths: 1, ChangeReason: reason})
	require.NoError(w.t, err)
	return out
}

func TestTom_QuotesDoChange_FivePercentNeedsFinanceOnly(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("lucas.mbeki", "PRO", 4000)
	approved := d.Revision
	d = w.revise("lucas.mbeki", d, 4200, "Supplier added the courier fee (+5%)")
	require.Equal(t, "revision_pending", d.Status)
	require.Equal(t, 4000_00, int(d.Amount.Amount), "the approved amount stays locked until Finance accepts")
	require.NotNil(t, d.PendingRevision)
	require.Equal(t, "pending_ack", d.PendingRevision.Status)
	require.True(t, d.PendingRevision.AckRequired)
	for _, s := range d.Steps {
		if s.RevisionID == d.PendingRevision.ID {
			t.Fatalf("a small increase must not create new approval steps: %+v", s)
		}
	}
	// the requester cannot acknowledge their own revision; Finance can
	_, err := w.app.Acknowledge(w.ctx, w.user("lucas.mbeki"), d.ID, d.Version)
	require.Error(t, err)
	d2, err := w.app.Acknowledge(w.ctx, w.user("tom.becker"), d.ID, d.Version)
	require.NoError(t, err)
	require.Equal(t, "approved", d2.Status)
	require.EqualValues(t, 4200_00, d2.Amount.Amount)
	require.Len(t, d2.Revisions, 2, "every revision is kept")
	require.Equal(t, approved.ID, d2.Revisions[0].ID)
	require.Equal(t, "superseded", d2.Revisions[0].Status)
}

func TestTom_ApprovedForFiveThousandThenSomeoneMakesItEight(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("lucas.mbeki", "PRO", 4000) // manager only
	old := d.Revision
	d = w.revise("lucas.mbeki", d, 8000, "Scope doubled (+100%)")
	require.Equal(t, "revision_pending", d.Status)
	require.Equal(t, "above_tolerance", d.PendingRevision.Kind)
	require.EqualValues(t, 4000_00, d.Amount.Amount, "locked")
	// approval runs again on the new revision: manager, then the COO because 8,000 is over 5,000
	var fresh []app.Step
	for _, s := range d.Steps {
		if s.RevisionID == d.PendingRevision.ID {
			fresh = append(fresh, s)
		}
	}
	require.Len(t, fresh, 2)
	// an approver holding the old version is refused
	_, err := w.app.Approve(w.ctx, w.user("emmanuel.kabila"), fresh[0].ID, d.Version-1, app.ApproveInput{})
	w.mustProblem(err, "stale_version")
	_, err = w.app.Approve(w.ctx, w.user("emmanuel.kabila"), fresh[0].ID, d.Version, app.ApproveInput{RevisionHash: old.ContentHash, ConfirmHold: true})
	w.mustProblem(err, "stale_revision")
	d = w.approve("emmanuel.kabila", d)
	require.Equal(t, "revision_pending", d.Status)
	d = w.approve("nadia.frost", d)
	require.Equal(t, "approved", d.Status)
	require.EqualValues(t, 8000_00, d.Amount.Amount)
	require.Len(t, d.Revisions, 2)
	diff, err := w.app.DiffRevisions(w.ctx, w.user("lucas.mbeki"), d.ID, 1, 2)
	require.NoError(t, err)
	require.Equal(t, "above_tolerance", diff.Classification)
	fields := map[string]bool{}
	for _, c := range diff.Changes {
		fields[c.Field] = true
	}
	require.True(t, fields["amount"] && fields["total_usd"])
}

func TestTom_RefusedRevisionLeavesTheApprovedAmount(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("lucas.mbeki", "PRO", 4000)
	d = w.revise("lucas.mbeki", d, 7000, "Bigger scope")
	s := w.pending(d)
	out, err := w.app.Reject(w.ctx, w.user("emmanuel.kabila"), s.ID, d.Version, app.RejectInput{Reason: "Stay with the original scope"})
	require.NoError(t, err)
	require.Equal(t, "approved", out.Status)
	require.EqualValues(t, 4000_00, out.Amount.Amount)
	require.Nil(t, out.PendingRevision)
	require.Equal(t, "rejected", out.Revisions[1].Status)
}

func TestDecreaseIsRecordedWithoutAskingAnyone(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("lucas.mbeki", "PRO", 4000)
	d = w.revise("lucas.mbeki", d, 3500, "Supplier discount")
	require.Equal(t, "approved", d.Status)
	require.EqualValues(t, 3500_00, d.Amount.Amount)
	require.Len(t, d.Revisions, 2)
	require.Equal(t, "decrease", d.Revisions[1].Kind)
}

func TestToleranceIsConfigurable(t *testing.T) {
	w := newWorld(t)
	_, err := w.app.CreatePolicyVersion(w.ctx, w.user("karim.saleh"), app.PolicyInput{Note: "No tolerance: every increase goes back to approvers", Config: policy.Config{COOThresholdUSDMinor: 500_000, TravelThresholdUSDMinor: 1_000_000, RevisionTolerancePct: 0, ReminderHours: 24, EscalationHours: 48}})
	require.NoError(t, err)
	d := w.approvedAt("lucas.mbeki", "PRO", 1000)
	d = w.revise("lucas.mbeki", d, 1010, "one percent")
	require.Equal(t, "above_tolerance", d.PendingRevision.Kind)
}

func TestNadia_NotJustAnyone_DelegationAllowlistAndWindow(t *testing.T) {
	w := newWorld(t)
	nadia, omar, daniel := w.user("nadia.frost"), w.user("omar.haddad"), w.user("daniel.reyes")
	in := func(to app.User) app.DelegationInput {
		return app.DelegationInput{DelegateID: to.ID, StartsAt: start.Add(-time.Hour), EndsAt: start.Add(72 * time.Hour), Reason: "On a flight"}
	}
	_, err := w.app.CreateDelegation(w.ctx, nadia, in(daniel))
	w.mustProblem(err, "delegate_not_allowed")
	dl, err := w.app.CreateDelegation(w.ctx, nadia, in(omar))
	require.NoError(t, err)
	require.Equal(t, "active", dl.State)

	d := w.raise("priya.nair", "PRO", usd(12000), nil)
	s := w.pending(d)
	require.Equal(t, w.ids["nadia.frost"], s.Approver.ID)
	// someone not covering is refused, the cover is accepted and the record says on behalf of
	_, err = w.app.Approve(w.ctx, daniel, s.ID, d.Version, app.ApproveInput{})
	w.mustProblem(err, "not_approver")
	require.Equal(t, 1, len(mustList(t, w, omar, "waiting_for_me")), "the deputy sees it in their own inbox")
	out, err := w.app.Approve(w.ctx, omar, s.ID, d.Version, app.ApproveInput{ConfirmHold: true})
	require.NoError(t, err)
	require.Equal(t, "approved", out.Status)
	require.Equal(t, "Omar Haddad", out.Steps[0].DecidedBy.DisplayName)
	require.Equal(t, "Nadia Frost", out.Steps[0].OnBehalfOf.DisplayName)
	var found bool
	for _, e := range out.Timeline {
		if e.Action == "step.approved" {
			require.Contains(t, e.Summary, "Omar Haddad approved")
			require.Contains(t, e.Summary, "on behalf of Nadia Frost")
			found = true
		}
	}
	require.True(t, found)

	// it ends on its date
	d2 := w.raise("priya.nair", "PRO", usd(12000), nil)
	w.clk.Advance(73 * time.Hour)
	_, err = w.app.Approve(w.ctx, omar, w.pending(d2).ID, d2.Version, app.ApproveInput{ConfirmHold: true})
	w.mustProblem(err, "not_approver")
	list, err := w.app.ListDelegations(w.ctx, nadia)
	require.NoError(t, err)
	require.Equal(t, "ended", list[0].State)
}

func TestDelegateCannotApproveTheirOwnRequest(t *testing.T) {
	w := newWorld(t)
	_, err := w.app.CreateDelegation(w.ctx, w.user("priya.nair"), app.DelegationInput{DelegateID: w.ids["emmanuel.kabila"], StartsAt: start.Add(-time.Hour), EndsAt: start.Add(48 * time.Hour)})
	require.NoError(t, err)
	d := w.raise("emmanuel.kabila", "PRO", usd(900), nil) // Emmanuel's manager is Priya, who has named Amara as cover
	_, err = w.app.Approve(w.ctx, w.user("emmanuel.kabila"), w.pending(d).ID, d.Version, app.ApproveInput{})
	w.mustProblem(err, "self_approval")
}

func mustList(t *testing.T, w *world, u app.User, scope string) []app.RequestSummary {
	p, err := w.app.ListRequests(w.ctx, u, app.ListFilter{Scope: scope})
	require.NoError(t, err)
	return p.Items
}

func TestFinance_InvoicePayAndTheVariance(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("sofia.marin", "PRO", 3000) // Sofia is in Finance
	tom := w.user("tom.becker")
	_, err := w.app.RecordInvoice(w.ctx, w.user("lucas.mbeki"), d.ID, d.Version, app.InvoiceInput{InvoiceRef: "X"})
	w.mustProblem(err, "forbidden")
	d, err = w.app.RecordInvoice(w.ctx, tom, d.ID, d.Version, app.InvoiceInput{InvoiceRef: "INV-77"})
	require.NoError(t, err)
	require.Equal(t, "invoiced", d.Status)
	// the payer cannot be the requester
	_, err = w.app.MarkPaid(w.ctx, w.user("sofia.marin"), d.ID, d.Version, app.PaymentInput{InvoiceRef: "INV-77", PaidAmount: usd(3000)})
	w.mustProblem(err, "payer_is_requester")
	d, err = w.app.MarkPaid(w.ctx, tom, d.ID, d.Version, app.PaymentInput{InvoiceRef: "INV-77", PaidAmount: usd(3112)})
	require.NoError(t, err)
	require.Equal(t, "paid", d.Status)
	require.Len(t, d.Payments, 1)
	require.True(t, d.Payments[0].DiffersFromApproved, "the paid amount may differ and is recorded")
	require.EqualValues(t, 112_00, *d.Payments[0].VarianceMinor)
	require.EqualValues(t, 3000_00, d.Amount.Amount, "approved amount is untouched")
	d, err = w.app.Close(w.ctx, tom, d.ID, d.Version)
	require.NoError(t, err)
	require.Equal(t, "closed", d.Status)
}

func TestQuoteOrReasonIsRequired(t *testing.T) {
	w := newWorld(t)
	u := w.user("lucas.mbeki")
	d, err := w.app.CreateRequest(w.ctx, u, app.RequestInput{Title: "Visa fee for a transferred engineer", CategoryID: w.cats["OTHER"], Amount: usd(250), TermMonths: 1})
	require.NoError(t, err)
	_, err = w.app.Submit(w.ctx, u, d.ID, d.Version)
	w.mustProblem(err, "quote_or_reason_required")
	reason := "There is no quote for a visa fee"
	d, err = w.app.UpdateRequest(w.ctx, u, d.ID, d.Version, app.RequestInput{Title: "Visa fee for a transferred engineer", CategoryID: w.cats["OTHER"], Amount: usd(250), TermMonths: 1, NoQuoteReason: &reason})
	require.NoError(t, err)
	d, err = w.app.Submit(w.ctx, u, d.ID, d.Version)
	require.NoError(t, err)
	require.Equal(t, "submitted", d.Status)
}

func TestNadia_ThreeYearContractCountsInFull(t *testing.T) {
	w := newWorld(t)
	d := w.raise("dev.kapoor", "IT_SW", app_money("USD", 100_000), func(in *app.RequestInput) {
		in.Title, in.TermMonths, in.AmountIsPerMonth = "Atlas licence, three years", 36, true // USD 1,000 a month
		id := w.projs["ATLAS"]
		in.ProjectID = &id
	})
	require.EqualValues(t, 3_600_000, d.TotalUSDMinor, "USD 36,000 is the commitment, not the USD 1,000 monthly price")
	var kinds []string
	for _, s := range d.Steps {
		kinds = append(kinds, s.Kind+":"+w.handleOf(s.Approver.ID)+":"+s.Status)
	}
	require.Equal(t, []string{"line_manager:daniel.reyes:pending", "it:daniel.reyes:skipped", "coo:nadia.frost:waiting"}, kinds)
}

func TestTom_TravelThresholdDiffers(t *testing.T) {
	w := newWorld(t)
	trip := w.projs["INDABA-27"]
	mk := func(usdWhole int64) app.RequestDetail {
		return w.raise("hassan.idris", "TRAVEL", usd(usdWhole), func(in *app.RequestInput) { in.ProjectID = &trip })
	}
	require.Len(t, mk(9999).Steps, 1, "9,999 USD on a trip does not reach the COO")
	require.Len(t, mk(10000).Steps, 2, "10,000 USD does")
}

func TestSplitPurchaseIsFlagged(t *testing.T) {
	w := newWorld(t)
	mod := func(in *app.RequestInput) { in.Vendor = "Lenovo Gulf" }
	a := w.raise("hassan.idris", "PRO", usd(3000), mod)
	require.False(t, a.SplitFlag)
	w.clk.Advance(5 * 24 * time.Hour)
	b := w.raise("hassan.idris", "PRO", usd(2900), mod)
	require.True(t, b.SplitFlag)
	require.Len(t, b.SplitRelated, 1)
	require.Equal(t, a.ID, b.SplitRelated[0].ID)
	require.Equal(t, "flagged", b.Recommendation.Verdict)
}

func TestPolicyChangeAppliesToNewRequestsOnly(t *testing.T) {
	w := newWorld(t)
	old := w.raise("lucas.mbeki", "PRO", usd(6000), nil)
	require.Len(t, old.Steps, 2)
	require.Equal(t, 1, *old.PolicyVersion)
	cfg := policy.V1()
	cfg.COOThresholdUSDMinor = 750_000
	pv, err := w.app.CreatePolicyVersion(w.ctx, w.user("karim.saleh"), app.PolicyInput{Note: "COO threshold to 7,500 after review", Config: cfg})
	require.NoError(t, err)
	require.Equal(t, 2, pv.Version)
	w.clk.Advance(time.Minute)
	nu := w.raise("lucas.mbeki", "PRO", usd(6000), nil)
	require.Len(t, nu.Steps, 1)
	require.Equal(t, 2, *nu.PolicyVersion)
	again, err := w.app.GetRequest(w.ctx, w.user("lucas.mbeki"), old.ID)
	require.NoError(t, err)
	require.Equal(t, 1, *again.PolicyVersion)
	require.Len(t, again.Steps, 2, "the earlier request keeps its route and version")
	_, err = w.app.CreatePolicyVersion(w.ctx, w.user("lucas.mbeki"), app.PolicyInput{Note: "x", Config: cfg})
	w.mustProblem(err, "forbidden")
}

func TestCategoriesCanBeReplaced(t *testing.T) {
	w := newWorld(t)
	list, err := w.app.ReplaceCategories(w.ctx, w.user("karim.saleh"), []app.Category{
		{Code: "IT_SW", Name: "Software and subscriptions", IsIT: true, Sort: 0, Active: true},
		{Code: "TRAVEL", Name: "Travel", Sort: 1, Active: true},
		{Code: "MINE_OPS", Name: "Mining operations", Sort: 2, Active: true},
	})
	require.NoError(t, err)
	require.Len(t, list, 3)
	all, _ := w.app.ListCategories(w.ctx, true)
	require.Greater(t, len(all), 3, "categories already used stay, hidden")
	_, err = w.app.ReplaceCategories(w.ctx, w.user("lucas.mbeki"), nil)
	w.mustProblem(err, "forbidden")
}

func TestChangesRequested_EditOpensNewRevisionAndResubmits(t *testing.T) {
	w := newWorld(t)
	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	s := w.pending(d)
	out, err := w.app.Reject(w.ctx, w.user("emmanuel.kabila"), s.ID, d.Version, app.RejectInput{Reason: "Please add the supplier name", RequestChanges: true})
	require.NoError(t, err)
	require.Equal(t, "changes_requested", out.Status)
	require.Len(t, out.Comments, 1)
	reason := "Supplier issues none"
	edited, err := w.app.UpdateRequest(w.ctx, w.user("lucas.mbeki"), d.ID, out.Version, app.RequestInput{Title: "Test request", Vendor: "Acme Ltd", CategoryID: w.cats["PRO"], Amount: usd(900), TermMonths: 1, NoQuoteReason: &reason})
	require.NoError(t, err)
	require.Len(t, edited.Revisions, 2, "what the approver saw is kept")
	again, err := w.app.Submit(w.ctx, w.user("lucas.mbeki"), d.ID, edited.Version)
	require.NoError(t, err)
	require.Equal(t, "submitted", again.Status)
	require.NotEqual(t, d.Revision.ContentHash, again.Revision.ContentHash)
	pending := 0
	for _, s := range again.Steps {
		if s.Status == "pending" && !s.Superseded {
			pending++
		}
	}
	require.Equal(t, 1, pending)
}

func TestReadReceiptMovesSubmittedToInReview(t *testing.T) {
	w := newWorld(t)
	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	require.Equal(t, "submitted", d.Status)
	out, err := w.app.OpenStep(w.ctx, w.user("emmanuel.kabila"), w.pending(d).ID)
	require.NoError(t, err)
	require.Equal(t, "in_review", out.Status)
	require.NotNil(t, out.Steps[0].ReadAt)
}

func TestEmailLinkNeverActsAndIsSingleUse(t *testing.T) {
	w := newWorld(t)
	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	s := w.pending(d)
	amara := w.user("emmanuel.kabila")
	tok, err := w.app.IssueActionToken(w.ctx, s.ID, "approve", time.Hour)
	require.NoError(t, err)
	// opening the link, many times, changes nothing
	for i := 0; i < 3; i++ {
		card, err := w.app.ResolveActionLink(w.ctx, amara, tok)
		require.NoError(t, err)
		require.True(t, card.CanAct)
	}
	got, _ := w.app.GetRequest(w.ctx, amara, d.ID)
	require.Equal(t, "submitted", got.Status)
	require.Equal(t, d.Version, got.Version)
	// a stranger with the link is refused
	_, err = w.app.ResolveActionLink(w.ctx, w.user("tom.becker"), tok)
	w.mustProblem(err, "forbidden")
	// acting consumes it
	out, err := w.app.Approve(w.ctx, amara, s.ID, d.Version, app.ApproveInput{LinkToken: tok})
	require.NoError(t, err)
	require.Equal(t, "approved", out.Status)
	_, err = w.app.ResolveActionLink(w.ctx, amara, tok)
	w.mustProblem(err, "link_expired")
	// a token bound to an older revision stops working when the revision changes
	d2 := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	tok2, _ := w.app.IssueActionToken(w.ctx, w.pending(d2).ID, "approve", time.Hour)
	w.clk.Advance(2 * time.Hour)
	_, err = w.app.ResolveActionLink(w.ctx, amara, tok2)
	w.mustProblem(err, "link_expired")
}

func TestVisibilitySQLAgreesWithTheDomainRules(t *testing.T) {
	w := newWorld(t)
	var reqs []app.RequestDetail
	reqs = append(reqs, w.raise("lucas.mbeki", "PRO", usd(900), nil))
	reqs = append(reqs, w.raise("lucas.mbeki", "PRO", usd(9000), func(in *app.RequestInput) { in.Sensitive = true }))
	reqs = append(reqs, w.raise("priya.nair", "PRO", usd(12000), nil))
	reqs = append(reqs, w.raise("leila.haddad", "IT_HW", app_money("CDF", 2_000_000_000), nil))
	reqs = append(reqs, w.raise("hassan.idris", "PRO", usd(700), func(in *app.RequestInput) { in.Sensitive = true }))
	reqs = append(reqs, w.raise("noor.siddiqui", "PRO", usd(500), nil))
	snap, err := w.app.Snapshot(w.ctx)
	require.NoError(t, err)
	for _, r := range reqs {
		row, err := w.app.LoadRequestRowForTest(w.ctx, r.ID)
		require.NoError(t, err)
		subj, err := w.app.SubjectOf(w.ctx, snap, row)
		require.NoError(t, err)
		for handle, id := range w.ids {
			u := snap.Users[id]
			want := access.CanView(access.Viewer{ID: u.ID, Roles: u.Roles}, subj)
			_, err := w.app.GetRequest(w.ctx, u, r.ID)
			got := err == nil
			require.Equal(t, want, got, "%s viewing %s (sensitive=%v): SQL and domain rule disagree", handle, r.Number, r.Sensitive)
		}
	}
}

func TestDashboardTotalsAddUp_TableMatchesMap(t *testing.T) {
	w := newWorld(t)
	w.approvedAt("lucas.mbeki", "PRO", 4000)
	w.raise("leila.haddad", "IT_HW", app_money("CDF", 2_000_000_000), nil)
	w.raise("grace.kimaro", "LOGI", app_money("TZS", 500_000_000), nil)
	w.raise("hassan.idris", "PRO", usd(700), func(in *app.RequestInput) { in.Sensitive = true })
	nadia := w.user("nadia.frost")
	sum, err := w.app.DashboardSummary(w.ctx, nadia, nil, nil, "site")
	require.NoError(t, err)
	var bySite int64
	for _, r := range sum.Breakdown {
		bySite += r.CommittedUSD
	}
	m, err := w.app.SpendMap(w.ctx, nadia)
	require.NoError(t, err)
	var onMap int64
	for _, s := range m.Sites {
		onMap += s.TotalUSD
	}
	require.Equal(t, bySite, onMap, "the table and the map show the same total")
	require.Equal(t, sum.Totals.PendingUSD+sum.Totals.ApprovedUSD, bySite)
	for _, g := range []string{"department", "category", "project", "trip"} {
		s2, err := w.app.DashboardSummary(w.ctx, nadia, nil, nil, g)
		require.NoError(t, err)
		var tot int64
		for _, r := range s2.Breakdown {
			tot += r.CommittedUSD
		}
		if g == "department" || g == "category" {
			require.Equal(t, bySite, tot, g)
		}
	}
	// Priya's view leaves out what she cannot see
	own, err := w.app.DashboardSummary(w.ctx, w.user("hassan.idris"), nil, nil, "site")
	require.NoError(t, err)
	require.EqualValues(t, 1, own.Totals.RequestCount)
}

func TestProjectAndTripRollUp(t *testing.T) {
	w := newWorld(t)
	trip := w.projs["INDABA-27"]
	for _, who := range []string{"joseph.mwangi", "hassan.idris", "zainab.ali", "wanjiru.kamau"} {
		w.raise(who, "TRAVEL", usd(2500), func(in *app.RequestInput) { in.ProjectID = &trip })
	}
	det, err := w.app.GetProject(w.ctx, w.user("nadia.frost"), trip)
	require.NoError(t, err)
	require.EqualValues(t, 4*2500_00, det.CommittedUSD, "what the trip cost, all together")
	require.Equal(t, 4, det.Travellers)
	require.Len(t, det.Requests, 4)
	// Joseph only sees the three people below him plus himself; the manager of one traveller sees only theirs
	fin, err := w.app.GetProject(w.ctx, w.user("tom.becker"), trip)
	require.NoError(t, err)
	require.EqualValues(t, 4*2500_00, fin.CommittedUSD)
	h, err := w.app.GetProject(w.ctx, w.user("hassan.idris"), trip)
	require.NoError(t, err)
	require.EqualValues(t, 2500_00, h.CommittedUSD, "a traveller sees the part of the trip they can see")
}

func TestWithdrawAndCancelNeedTheRightPerson(t *testing.T) {
	w := newWorld(t)
	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	_, err := w.app.Withdraw(w.ctx, w.user("hassan.idris"), d.ID, d.Version, "")
	w.mustProblem(err, "forbidden")
	out, err := w.app.Withdraw(w.ctx, w.user("lucas.mbeki"), d.ID, d.Version, "no longer needed")
	require.NoError(t, err)
	require.Equal(t, "withdrawn", out.Status)
	_, err = w.app.Submit(w.ctx, w.user("lucas.mbeki"), d.ID, out.Version)
	w.mustProblem(err, "illegal_transition")

	a := w.approvedAt("lucas.mbeki", "PRO", 900)
	_, err = w.app.Cancel(w.ctx, w.user("lucas.mbeki"), a.ID, a.Version, " ")
	w.mustProblem(err, "reason_required")
	c, err := w.app.Cancel(w.ctx, w.user("lucas.mbeki"), a.ID, a.Version, "Supplier withdrew the offer")
	require.NoError(t, err)
	require.Equal(t, "cancelled", c.Status)
}

func TestAfterTheFactRequiresAReasonAndIsFlagged(t *testing.T) {
	w := newWorld(t)
	u := w.user("baraka.mushi")
	reason := "no quote possible"
	d, err := w.app.CreateRequest(w.ctx, u, app.RequestInput{Title: "Generator repair already done", CategoryID: w.cats["FAC"], Amount: usd(1400), TermMonths: 1, NoQuoteReason: &reason, AfterTheFact: true})
	require.NoError(t, err)
	_, err = w.app.Submit(w.ctx, u, d.ID, d.Version)
	require.Error(t, err)
	why := "Failed on a night shift and trucks could not move"
	d, err = w.app.UpdateRequest(w.ctx, u, d.ID, d.Version, app.RequestInput{Title: "Generator repair already done", CategoryID: w.cats["FAC"], Amount: usd(1400), TermMonths: 1, NoQuoteReason: &reason, AfterTheFact: true, AfterTheFactReason: &why})
	require.NoError(t, err)
	d, err = w.app.Submit(w.ctx, u, d.ID, d.Version)
	require.NoError(t, err)
	require.True(t, d.AfterTheFact)
	require.Equal(t, "flagged", d.Recommendation.Verdict)
}

func TestAuditChainDetectsTampering(t *testing.T) {
	w := newWorld(t)
	w.approvedAt("lucas.mbeki", "PRO", 900)
	v, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, v.OK)
	require.GreaterOrEqual(t, v.Checked, int64(3))
	_, err = w.pool.Exec(w.ctx, `UPDATE audit_log SET summary='nothing to see' WHERE seq=2`)
	require.Error(t, err, "the table refuses updates")
	_, err = w.pool.Exec(w.ctx, `DELETE FROM audit_log WHERE seq=2`)
	require.Error(t, err, "and deletes")
	// someone with the keys switches the trigger off and edits a row anyway
	_, err = w.pool.Exec(w.ctx, `ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update`)
	require.NoError(t, err)
	_, err = w.pool.Exec(w.ctx, `UPDATE audit_log SET summary='Amara approved nothing' WHERE seq=2`)
	require.NoError(t, err)
	v, err = w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.False(t, v.OK)
	require.EqualValues(t, 2, *v.FirstBadSeq)
}

func TestADraftIsPrivateToItsAuthor(t *testing.T) {
	w := newWorld(t)
	u := w.user("lucas.mbeki")
	reason := "none"
	d, err := w.app.CreateRequest(w.ctx, u, app.RequestInput{Title: "Half written request", CategoryID: w.cats["PRO"], Amount: usd(900), TermMonths: 1, NoQuoteReason: &reason})
	require.NoError(t, err)
	for _, who := range []string{"emmanuel.kabila", "priya.nair", "nadia.frost", "tom.becker", "karim.saleh"} {
		_, err := w.app.GetRequest(w.ctx, w.user(who), d.ID)
		w.mustProblem(err, "not_found")
		require.Empty(t, mustList(t, w, w.user(who), "all"), who)
	}
	_, err = w.app.GetRequest(w.ctx, u, d.ID)
	require.NoError(t, err)
	_, err = w.app.Submit(w.ctx, u, d.ID, d.Version)
	require.NoError(t, err)
	_, err = w.app.GetRequest(w.ctx, w.user("emmanuel.kabila"), d.ID)
	require.NoError(t, err, "once submitted the manager sees it")
}
