package app_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
)

// One file per answer set: each test is named after the answer it holds Preflight to.

func kinds(d app.RequestDetail) []string {
	var out []string
	for _, s := range d.Steps {
		if !s.Superseded && s.Status != "skipped" {
			out = append(out, s.Kind+":"+s.Approver.DisplayName)
		}
	}
	return out
}

func (w *world) cover(from, to string) {
	w.t.Helper()
	_, err := w.app.CreateDelegation(w.ctx, w.user(from), app.DelegationInput{
		DelegateID: w.ids[to], StartsAt: w.clk.Now().Add(-time.Hour), EndsAt: w.clk.Now().Add(5 * 24 * time.Hour), Reason: "Away"})
	require.NoError(w.t, err)
}

func (w *world) tryApprove(who string, d app.RequestDetail) error {
	w.t.Helper()
	_, err := w.app.Approve(w.ctx, w.user(who), w.pending(d).ID, d.Version, app.ApproveInput{RevisionHash: d.Revision.ContentHash, ConfirmHold: true})
	return err
}

func (w *world) onlyCOOStep(requester string, amount int64) app.RequestDetail {
	w.t.Helper()
	d := w.raise(requester, "PRO", usd(amount), nil)
	for w.handleOf(w.pending(d).Approver.ID) != "nadia.frost" {
		d = w.approve(w.handleOf(w.pending(d).Approver.ID), d)
	}
	return d
}

// ----- 1. thresholds -----

func TestNadia1_FiveThousandGeneralAndTwoThousandTravel(t *testing.T) {
	w := newWorld(t)
	trip := w.projs["NBO-MISSION"]
	travel := func(in *app.RequestInput) { in.ProjectID = &trip }
	require.NotContains(t, kinds(w.raise("lucas.mbeki", "PRO", usd(4999), nil)), "coo:Nadia Frost")
	require.Contains(t, kinds(w.raise("lucas.mbeki", "PRO", usd(5000), nil)), "coo:Nadia Frost")
	require.NotContains(t, kinds(w.raise("lucas.mbeki", "TRAVEL", usd(1999), travel)), "coo:Nadia Frost")
	require.Contains(t, kinds(w.raise("lucas.mbeki", "TRAVEL", usd(2000), travel)), "coo:Nadia Frost")
}

func TestNadia1_ThresholdsAreEditablePolicyData(t *testing.T) {
	w := newWorld(t)
	all, err := w.app.ListPolicies(w.ctx)
	require.NoError(t, err)
	cfg := all[0].Config
	require.EqualValues(t, 5000_00, cfg.COOThresholdUSDMinor)
	require.EqualValues(t, 2000_00, cfg.TravelThresholdUSDMinor)
	require.EqualValues(t, 25000_00, cfg.DelegateCapUSDMinor)
	cfg.COOThresholdUSDMinor = 7000_00
	_, err = w.app.CreatePolicyVersion(w.ctx, w.user("karim.saleh"), app.PolicyInput{Config: cfg, Note: "Finance confirmed the matrix"})
	require.NoError(t, err)
	require.NotContains(t, kinds(w.raise("lucas.mbeki", "PRO", usd(6000), nil)), "coo:Nadia Frost")
}

// ----- 2. subscriptions -----

func TestNadia2_SubscriptionIsApprovedOnceOnTheAnnualTotal(t *testing.T) {
	w := newWorld(t)
	renew := "2027-12-01"
	d := w.raise("lucas.mbeki", "PRO", usd(500), func(in *app.RequestInput) {
		in.Recurring, in.AmountIsPerMonth, in.RenewalDate = true, true, &renew
	})
	require.EqualValues(t, 6000_00, d.TotalUSDMinor, "500 a month is judged as 6,000 for the year")
	require.Equal(t, 12, d.Revision.TermMonths)
	require.Contains(t, kinds(d), "coo:Nadia Frost")
	for d.Status != "approved" {
		d = w.approve(w.handleOf(w.pending(d).Approver.ID), d)
	}
}

func TestNadia2_SubscriptionLongerThanAYearIsRefused(t *testing.T) {
	w := newWorld(t)
	reason := "none"
	_, err := w.app.CreateRequest(w.ctx, w.user("lucas.mbeki"), app.RequestInput{Title: "Three year licence", CategoryID: w.cats["PRO"],
		Amount: usd(100), AmountIsPerMonth: true, TermMonths: 36, Recurring: true, NoQuoteReason: &reason})
	w.mustProblem(err, "validation")
}

// ----- 3. no tolerance after approval -----

func TestNadia3_AnyIncreaseAfterApprovalIsBlocked(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("lucas.mbeki", "PRO", 1000)
	for _, more := range []money.Money{{Amount: 1000_01, Currency: "USD"}, usd(1050), usd(2000)} {
		_, err := w.reviseWith("lucas.mbeki", d, app.RevisionInput{Amount: more, TermMonths: 1, ChangeReason: "Quote went up"})
		w.mustProblem(err, "new_request_required")
	}
	other := "Something else entirely"
	_, err := w.reviseWith("lucas.mbeki", d, app.RevisionInput{Amount: usd(1000), TermMonths: 1, ChangeReason: "Same price", Description: &other})
	w.mustProblem(err, "new_request_required")
}

func TestNadia3_DecreaseIsAllowedAndRecorded(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("lucas.mbeki", "PRO", 1000)
	d = w.revise("lucas.mbeki", d, 900, "Discount")
	require.Equal(t, "approved", d.Status)
	require.EqualValues(t, 900_00, d.Amount.Amount)
	require.Len(t, d.Revisions, 2)
	_, err := w.reviseWith("lucas.mbeki", d, app.RevisionInput{Amount: usd(1000), TermMonths: 1, ChangeReason: "Back up"})
	w.mustProblem(err, "new_request_required")
}

func TestNadia3_NewRequestIsLinkedToTheOldOneAndReplacesItWhenApproved(t *testing.T) {
	w := newWorld(t)
	old := w.approvedAt("lucas.mbeki", "PRO", 1000)
	d, err := w.app.FollowUp(w.ctx, w.user("lucas.mbeki"), old.ID)
	require.NoError(t, err)
	require.Equal(t, "draft", d.Status)
	require.Equal(t, old.Number, d.Replaces.Number)
	_, err = w.app.FollowUp(w.ctx, w.user("lucas.mbeki"), old.ID)
	w.mustProblem(err, "follow_up_exists")

	reason := "New quote on the way"
	d, err = w.app.UpdateRequest(w.ctx, w.user("lucas.mbeki"), d.ID, d.Version, app.RequestInput{Title: d.Title, CategoryID: d.Category.ID, Amount: usd(1200), NoQuoteReason: &reason})
	require.NoError(t, err)
	d, err = w.app.Submit(w.ctx, w.user("lucas.mbeki"), d.ID, d.Version)
	require.NoError(t, err)
	mid, err := w.app.GetRequest(w.ctx, w.user("lucas.mbeki"), old.ID)
	require.NoError(t, err)
	require.Equal(t, "approved", mid.Status, "the old approval stands until the new one is approved")
	require.Equal(t, d.Number, mid.ReplacedBy.Number)

	for d.Status != "approved" {
		d = w.approve(w.handleOf(w.pending(d).Approver.ID), d)
	}
	after, err := w.app.GetRequest(w.ctx, w.user("lucas.mbeki"), old.ID)
	require.NoError(t, err)
	require.Equal(t, "cancelled", after.Status, "so the spend is not counted twice")
	require.EqualValues(t, 1000_00, after.Amount.Amount, "the decided record keeps its amount")
}

func TestNadia3_PayingMoreThanApprovedIsBlocked(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("sofia.marin", "PRO", 3000)
	_, err := w.app.MarkPaid(w.ctx, w.user("tom.becker"), d.ID, d.Version, app.PaymentInput{InvoiceRef: "INV-9", PaidAmount: money.Money{Amount: 3000_01, Currency: "USD"}})
	w.mustProblem(err, "paid_exceeds_approved")
	out, err := w.app.MarkPaid(w.ctx, w.user("tom.becker"), d.ID, d.Version, app.PaymentInput{InvoiceRef: "INV-9", PaidAmount: usd(3000)})
	require.NoError(t, err)
	require.Equal(t, "paid", out.Status)
}

func TestNadia3_ALinkedRequestCannotGoInOnceTheOldOneIsPaid(t *testing.T) {
	w := newWorld(t)
	old := w.approvedAt("sofia.marin", "PRO", 1000)
	d, err := w.app.FollowUp(w.ctx, w.user("sofia.marin"), old.ID)
	require.NoError(t, err)
	_, err = w.app.MarkPaid(w.ctx, w.user("tom.becker"), old.ID, old.Version, app.PaymentInput{InvoiceRef: "INV-1", PaidAmount: usd(1000)})
	require.NoError(t, err)
	reason := "none"
	d, err = w.app.UpdateRequest(w.ctx, w.user("sofia.marin"), d.ID, d.Version, app.RequestInput{Title: d.Title, CategoryID: d.Category.ID, Amount: usd(1200), NoQuoteReason: &reason})
	require.NoError(t, err)
	_, err = w.app.Submit(w.ctx, w.user("sofia.marin"), d.ID, d.Version)
	w.mustProblem(err, "replaced_request_settled")
}

// ----- 4. delegation: one person, set dates; the never-delegated rules are our proposal -----

func TestNadia4_AnyoneSheChoosesCoversForTheDates(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "thandi.nkosi") // no allowed list
	d := w.onlyCOOStep("hassan.idris", 6000)
	require.NoError(t, w.tryApprove("thandi.nkosi", d))
}

func TestNadia4_OneDelegateAtATimeAndOnlyThePersonPicks(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "omar.haddad")
	in := app.DelegationInput{DelegateID: w.ids["priya.nair"], StartsAt: start.Add(24 * time.Hour), EndsAt: start.Add(48 * time.Hour)}
	_, err := w.app.CreateDelegation(w.ctx, w.user("nadia.frost"), in)
	w.mustProblem(err, "one_delegate")
	in.DelegatorID = w.ids["nadia.frost"]
	_, err = w.app.CreateDelegation(w.ctx, w.user("karim.saleh"), in)
	w.mustProblem(err, "forbidden")
}

func TestNadia4_DelegateNeverApprovesWhatTheyRaisedOrWhatPaysThemOrTheirOwnLine(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "priya.nair")

	// raised it
	own := w.onlyCOOStep("priya.nair", 6000)
	require.Error(t, w.tryApprove("priya.nair", own))

	// pays them
	paid := w.raise("hassan.idris", "PRO", usd(6000), func(in *app.RequestInput) { in.Vendor = "Priya Nair Consulting" })
	paid = w.approve("joseph.mwangi", paid)
	w.mustProblem(w.tryApprove("priya.nair", paid), "delegate_pays_self")

	// their own reporting line (Lucas reports to Emmanuel, who reports to Priya)
	line := w.onlyCOOStep("lucas.mbeki", 6000)
	w.mustProblem(w.tryApprove("priya.nair", line), "delegate_own_line")

	// the person away can still decide all of them
	require.NoError(t, w.tryApprove("nadia.frost", line))
}

func TestNadia4_AboveTheCapWaitsForHerOrGoesToTheHeadOfFinance(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "omar.haddad")
	at := w.onlyCOOStep("hassan.idris", 25000)
	require.NoError(t, w.tryApprove("omar.haddad", at), "the cap itself is still delegated")

	over := w.onlyCOOStep("hassan.idris", 25001)
	w.mustProblem(w.tryApprove("omar.haddad", over), "delegate_over_cap")
	view, err := w.app.GetRequest(w.ctx, w.user("omar.haddad"), over.ID)
	require.NoError(t, err)
	require.Nil(t, view.Permissions.CanApproveStepID)
	require.NotNil(t, view.Permissions.CoverBlockedReason)
	require.Error(t, w.tryApprove("sofia.marin", over), "only the Head of Finance, not all of Finance")

	cards, err := w.app.ListApprovals(w.ctx, w.user("tom.becker"), "pending")
	require.NoError(t, err)
	var listed bool
	for _, c := range cards {
		listed = listed || (c.Request.ID == over.ID && c.CanAct)
	}
	require.True(t, listed, "the Head of Finance sees it while she is away")
	out, err := w.app.Approve(w.ctx, w.user("tom.becker"), w.pending(over).ID, over.Version, app.ApproveInput{RevisionHash: over.Revision.ContentHash, ConfirmHold: true})
	require.NoError(t, err)
	require.Equal(t, "approved", out.Status)
}

func TestNadia4_HeadOfFinanceHasNoStandInWhenSheIsNotAway(t *testing.T) {
	w := newWorld(t)
	over := w.onlyCOOStep("hassan.idris", 30000)
	require.Error(t, w.tryApprove("tom.becker", over))
}

func TestNadia4_DelegateCannotChangePolicyThresholdsOrTheDelegation(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "karim.saleh") // an administrator
	all, err := w.app.ListPolicies(w.ctx)
	require.NoError(t, err)
	cfg := all[0].Config
	cfg.DelegateCapUSDMinor = 1_000_000_00
	_, err = w.app.CreatePolicyVersion(w.ctx, w.user("karim.saleh"), app.PolicyInput{Config: cfg, Note: "raise my cap"})
	w.mustProblem(err, "delegate_cannot_change")
	list, err := w.app.ListDelegations(w.ctx, w.user("nadia.frost"))
	require.NoError(t, err)
	w.mustProblem(w.app.RevokeDelegation(w.ctx, w.user("karim.saleh"), list[0].ID), "delegate_cannot_change")
	require.NoError(t, w.app.RevokeDelegation(w.ctx, w.user("nadia.frost"), list[0].ID))
}

// ----- 5. visibility: heads see their department; the sensitive flag is parked -----

func TestNadia5_HeadsSeeTheirOwnDepartmentOnly(t *testing.T) {
	w := newWorld(t)
	d := w.raise("hassan.idris", "PRO", usd(900), nil) // Trading
	_, err := w.app.GetRequest(w.ctx, w.user("joseph.mwangi"), d.ID)
	require.NoError(t, err)
	_, err = w.app.GetRequest(w.ctx, w.user("fatima.alzaabi"), d.ID)
	w.mustProblem(err, "not_found")
}

func TestNadia5_ParkedFlagIsHiddenButWhatItRestrictedStaysRestricted(t *testing.T) {
	w := newWorld(t)
	// a request restricted before the flag was parked
	d := w.raise("noor.siddiqui", "PRO", usd(2200), func(in *app.RequestInput) { in.Sensitive = true })
	_, err := w.app.GetRequest(w.ctx, w.user("karim.saleh"), d.ID)
	w.mustProblem(err, "not_found")

	raw, err := json.Marshal(d)
	require.NoError(t, err)
	require.NotContains(t, string(raw), `"sensitive"`)
	var in app.RequestInput
	require.NoError(t, json.Unmarshal([]byte(`{"sensitive":true}`), &in))
	require.False(t, in.Sensitive, "the API cannot set it")
	in.Title, in.CategoryID, in.Amount = "Asked to restrict", w.cats["PRO"], usd(10)
	_, err = w.app.CreateRequest(w.ctx, w.user("noor.siddiqui"), in)
	w.mustProblem(err, "validation") // refused, never silently dropped

	// editing and copying keep the restriction
	d = w.approve("fatima.alzaabi", d)
	require.Equal(t, "approved", d.Status)
	next, err := w.app.FollowUp(w.ctx, w.user("noor.siddiqui"), d.ID)
	require.NoError(t, err)
	reason := "none"
	next, err = w.app.UpdateRequest(w.ctx, w.user("noor.siddiqui"), next.ID, next.Version, app.RequestInput{Title: "Edited", CategoryID: next.Category.ID, Amount: usd(2300), NoQuoteReason: &reason})
	require.NoError(t, err)
	next, err = w.app.Submit(w.ctx, w.user("noor.siddiqui"), next.ID, next.Version)
	require.NoError(t, err)
	_, err = w.app.GetRequest(w.ctx, w.user("karim.saleh"), next.ID)
	w.mustProblem(err, "not_found")
}

// ----- 6. IT: line manager first, then the COO -----

func TestNadia6_ITGoesToTheLineManagerThenTheCOO(t *testing.T) {
	w := newWorld(t)
	d := w.raise("lucas.mbeki", "IT_HW", usd(80), nil)
	require.Equal(t, []string{"line_manager:Emmanuel Kabila", "it:Nadia Frost"}, kinds(d))
	big := w.raise("lucas.mbeki", "IT_HW", usd(9000), nil)
	require.Equal(t, []string{"line_manager:Emmanuel Kabila", "it:Nadia Frost"}, kinds(big), "she is not asked twice")
	require.False(t, w.user("daniel.reyes").Has("it_approver"))
}

// ----- 7. month-end exchange rate -----

func TestNadia7_RequestsLockTheLatestPublishedMonthEndRate(t *testing.T) {
	w := newWorld(t) // clock: 8 December 2026, November month-end published
	tom := w.user("tom.becker")
	d := w.raise("leila.haddad", "PRO", app_money("CDF", 2_000_000_00), nil)
	require.Equal(t, "2026-11", *d.Revision.FxMonth)
	require.Equal(t, "0.0003500000", d.Revision.FxRate)

	_, err := w.app.PutFxRate(w.ctx, tom, app.FxRate{Currency: "CDF", USDPerUnit: "0.0004", Month: "2026-12"})
	require.Error(t, err, "December has not ended")
	_, err = w.app.PutFxRate(w.ctx, w.user("karim.saleh"), app.FxRate{Currency: "CDF", USDPerUnit: "0.0004", Month: "2026-11"})
	w.mustProblem(err, "forbidden")

	w.clk.Set(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	same := w.raise("leila.haddad", "PRO", app_money("CDF", 2_000_000_00), nil)
	require.Equal(t, "2026-11", *same.Revision.FxMonth, "latest published, even when Finance is late")
	_, err = w.app.PutFxRate(w.ctx, tom, app.FxRate{Currency: "CDF", USDPerUnit: "0.0004", Month: "2026-12"})
	require.NoError(t, err)
	late := w.raise("leila.haddad", "PRO", app_money("CDF", 2_000_000_00), nil)
	require.Equal(t, "2026-12", *late.Revision.FxMonth)
	require.Equal(t, "0.0004000000", late.Revision.FxRate)
	again, err := w.app.GetRequest(w.ctx, w.user("leila.haddad"), d.ID)
	require.NoError(t, err)
	require.Equal(t, "0.0003500000", again.Revision.FxRate, "a locked rate never moves")
}
