package app_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

func (w *world) reviseWith(who string, d app.RequestDetail, in app.RevisionInput) (app.RequestDetail, error) {
	return w.app.Revise(w.ctx, w.user(who), d.ID, d.Version, in)
}

func TestFxRateIsKeptAtSubmissionAndRecordedAtApproval(t *testing.T) {
	w := newWorld(t)
	d := w.raise("leila.haddad", "IT_HW", app_money("CDF", 2_000_000_000), nil)
	require.Equal(t, "0.0003500000", d.Revision.FxRate)
	require.Nil(t, d.Revision.ApprovalFxRate, "nothing is recorded before approval")
	// the rate moves before the last approver decides
	_, err := w.pool.Exec(w.ctx, `INSERT INTO fx_rates (currency, usd_per_unit, as_of) VALUES ('CDF', 0.0004, $1::date)`, "2026-12-31")
	require.NoError(t, err)
	w.clk.Set(time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)) // December's month-end rate is now the latest
	for d.Status != "approved" {
		d = w.approve(w.handleOf(w.pending(d).Approver.ID), d)
	}
	require.Equal(t, "0.0003500000", d.Revision.FxRate, "the submission rate never moves")
	require.EqualValues(t, 700_000, d.Revision.TotalUSDMinor)
	require.NotNil(t, d.Revision.ApprovalFxRate)
	require.Contains(t, *d.Revision.ApprovalFxRate, "0.0004")
	require.EqualValues(t, 800_000, *d.Revision.ApprovalTotalUSDMinor)
	require.NotNil(t, d.Revision.ApprovalFxAt)
}
