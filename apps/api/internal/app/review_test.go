package app_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cover"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/jobs"
)

func TestCoverA_WhatTheCoverIsBarredFromIsNotReadable(t *testing.T) {
	w := newWorld(t)
	w.cover("nadia.frost", "priya.nair")
	own := w.onlyCOOStep("lucas.mbeki", 6000) // her reporting line
	require.False(t, w.canRead("omar.haddad", own.ID))
	_, err := w.app.GetRequest(w.ctx, w.user("omar.haddad"), own.ID)
	w.mustProblem(err, "not_found")
	pays := w.raise("hassan.idris", "PRO", usd(6000), func(in *app.RequestInput) { in.Vendor = "Priya Nair Consulting"; in.Sensitive = true })
	pays = w.approve("joseph.mwangi", pays)
	require.False(t, w.canRead("priya.nair", pays.ID), "restricted and it pays her")
	require.False(t, w.listed("priya.nair", pays.ID, app.ListFilter{Scope: "waiting_for_me"}))
}

// A delegate who could not decide the step is not the one the ladder hands it to.
func TestEscalationSkipsABarredDelegate(t *testing.T) {
	w := newWorld(t)
	// Emmanuel's approver is away; the deputy chosen is in the requester's reporting line
	_, err := w.app.CreateDelegation(w.ctx, w.user("emmanuel.kabila"), app.DelegationInput{DelegateID: w.ids["priya.nair"], StartsAt: start.Add(-time.Hour), EndsAt: start.Add(200 * time.Hour)})
	require.NoError(t, err)
	_, err = w.pool.Exec(w.ctx, `UPDATE users SET manager_id=$2 WHERE id=$1`, w.ids["emmanuel.kabila"], w.ids["joseph.mwangi"])
	require.NoError(t, err)
	_, err = w.pool.Exec(w.ctx, `UPDATE users SET manager_id=$2 WHERE id=$1`, w.ids["lucas.mbeki"], w.ids["emmanuel.kabila"])
	require.NoError(t, err)
	d := w.raise("lucas.mbeki", "PRO", usd(900), func(in *app.RequestInput) { in.Vendor = "Priya Nair" })
	w.clk.Advance(49 * time.Hour)
	e := &jobs.Escalator{Pool: w.pool, Clock: w.clk}
	_, err = e.Run(w.ctx, w.pending(d).ID)
	require.NoError(t, err)
	var to string
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT COALESCE(escalated_to::text,'') FROM approval_steps WHERE id=$1`, w.pending(d).ID).Scan(&to))
	require.Equal(t, w.ids["joseph.mwangi"], to, "the manager is asked, not the delegate who would be refused")
}

func TestNadia4_NoAdministrativeChangesWhileCovering(t *testing.T) {
	w := newWorld(t)
	w.cover("priya.nair", "emmanuel.kabila")
	w.cover("nadia.frost", "karim.saleh") // an administrator
	karim := w.user("karim.saleh")
	cats, err := w.app.ListCategories(w.ctx, false)
	require.NoError(t, err)
	_, err = w.app.ReplaceCategories(w.ctx, karim, cats)
	w.mustProblem(err, "delegate_cannot_change")
	roles := []string{"requester", "coo"}
	_, err = w.app.UpdateUser(w.ctx, karim, karim.ID, app.UserPatch{Roles: &roles}, nil)
	w.mustProblem(err, "delegate_cannot_change")
	others, err := w.app.ListDelegations(w.ctx, w.user("priya.nair"))
	require.NoError(t, err)
	w.mustProblem(w.app.RevokeDelegation(w.ctx, karim, others[0].ID), "delegate_cannot_change")
}

func TestNadia3_ANewQuoteAtTheSameAmountIsOnTheRecord(t *testing.T) {
	w := newWorld(t)
	d := w.approvedAt("lucas.mbeki", "PRO", 1000)
	var att string
	require.NoError(t, w.pool.QueryRow(w.ctx, `INSERT INTO attachments (kind, filename, content_type, size_bytes, sha256, storage_key, uploaded_by)
VALUES ('quote','new.pdf','application/pdf',1,'x','none',$1) RETURNING id::text`, w.ids["lucas.mbeki"]).Scan(&att))
	out, err := w.reviseWith("lucas.mbeki", d, app.RevisionInput{Amount: usd(1000), ChangeReason: "Reissued quote", QuoteAttachmentID: &att})
	require.NoError(t, err)
	require.Equal(t, "approved", out.Status)
	require.Equal(t, 2, *out.ApprovedRevisionNo)
	var n int
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT count(*) FROM audit_log WHERE action='request.quote_replaced' AND request_id=$1`, d.ID).Scan(&n))
	require.Equal(t, 1, n)
}

func TestNadia7_ADraftSavesWithoutARateAndSubmitSaysWhichIsMissing(t *testing.T) {
	w := newWorld(t)
	_, err := w.pool.Exec(w.ctx, `DELETE FROM fx_rates WHERE currency='CDF'`)
	require.NoError(t, err)
	u := w.user("lucas.mbeki")
	reason := "none"
	d, err := w.app.CreateRequest(w.ctx, u, app.RequestInput{Title: "Pump spares", CategoryID: w.cats["PRO"], Amount: app_money("CDF", 100_000_00), NoQuoteReason: &reason})
	require.NoError(t, err, "a draft can always be saved")
	_, err = w.app.Submit(w.ctx, u, d.ID, d.Version)
	w.mustProblem(err, "no_fx_rate")
	require.Contains(t, err.Error(), "Finance has not published the November 2026 rate for CDF")
}

func TestNadia7_ARateRequestsUseCannotBeChanged(t *testing.T) {
	w := newWorld(t)
	tom := w.user("tom.becker")
	_, err := w.app.PutFxRate(w.ctx, tom, app.FxRate{Currency: "CDF", USDPerUnit: "0.0004", Month: "2026-11"})
	require.NoError(t, err, "nothing uses it yet")
	w.raise("leila.haddad", "PRO", app_money("CDF", 100_000_00), nil)
	_, err = w.app.PutFxRate(w.ctx, tom, app.FxRate{Currency: "CDF", USDPerUnit: "0.0005", Month: "2026-11"})
	w.mustProblem(err, "rate_in_use")
	_, err = w.app.PutFxRate(w.ctx, tom, app.FxRate{Currency: "CDF", USDPerUnit: "0.0004", Month: "2026-11"})
	require.NoError(t, err, "saying the same again changes nothing")
}

func TestNadia7_ApprovalRateFallbackIsSaid(t *testing.T) {
	w := newWorld(t)
	d := w.raise("leila.haddad", "PRO", app_money("CDF", 100_000_00), nil)
	_, err := w.pool.Exec(w.ctx, `DELETE FROM fx_rates WHERE currency='CDF'`)
	require.NoError(t, err)
	for d.Status != "approved" {
		d = w.approve(w.handleOf(w.pending(d).Approver.ID), d)
	}
	require.True(t, d.Revision.ApprovalFxFallback)
}

// Routing, standing in above the cover limit and notifications name the same Head of Finance.
func TestOneHeadOfFinanceLookup(t *testing.T) {
	w := newWorld(t)
	id, err := cover.HeadOfFinance(w.ctx, w.pool)
	require.NoError(t, err)
	require.Equal(t, w.ids["tom.becker"], id)
	d := w.raise("nadia.frost", "PRO", usd(100), nil) // nobody above her
	require.Equal(t, id, w.pending(d).Approver.ID)
}
