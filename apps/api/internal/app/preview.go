package app

import (
	"context"
	"fmt"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
)

type RoutePreview struct {
	Steps               []Step   `json:"steps"`
	PolicyVersion       int      `json:"policy_version"`
	ThresholdAppliedUSD int64    `json:"threshold_applied_usd_minor"`
	TotalUSDMinor       int64    `json:"total_usd_minor"`
	SplitFlag           bool     `json:"split_flag"`
	Notes               []string `json:"notes"`
	Blockers            []string `json:"blockers"`
	Consequence         *string  `json:"consequence"`
	FxRate              string   `json:"fx_rate"`
}

// PreviewRoute shows the person who raised a draft who will be asked, why, and what stops it being submitted. It changes nothing.
func (a *App) PreviewRoute(ctx context.Context, viewer User, id string) (RoutePreview, error) {
	r, err := a.loadRequestRow(ctx, id)
	if err != nil {
		return RoutePreview{}, err
	}
	if !r.actsFor(viewer.ID) {
		if ok, _ := a.canViewRequest(ctx, viewer, id); !ok {
			return RoutePreview{}, NotFound("request")
		}
		if err := a.auditCoverReads(ctx, viewer, "preview", id); err != nil {
			return RoutePreview{}, err
		}
	}
	out := RoutePreview{Steps: []Step{}, Notes: []string{}, Blockers: []string{}}
	rev, err := a.loadRevision(ctx, r.CurrentRev)
	if err != nil {
		return out, err
	}
	cat, err := a.loadCategory(ctx, r.CategoryID)
	if err != nil {
		return out, err
	}
	pol, err := a.currentPolicy(ctx)
	if err != nil {
		return out, err
	}
	out.PolicyVersion = pol.Version
	now := a.Clock.Now()
	pr, err := a.price(ctx, rev.Money(), rev.PerMonth, rev.Term, now)
	if err != nil {
		out.Blockers = append(out.Blockers, err.Error())
		return out, nil
	}
	rev.FxRate, rev.AmountUSD, rev.TotalUSD = pr.Rate.Decimal(), pr.AmountUSD, pr.TotalUSD
	out.TotalUSDMinor, out.FxRate = pr.TotalUSD, pr.Rate.String()
	out.ThresholdAppliedUSD = pol.Config.Threshold(cat.travel())
	for _, f := range a.submitProblems(ctx, r, rev, cat) {
		out.Blockers = append(out.Blockers, f.Message)
	}
	requester, err := a.UserByID(ctx, r.RequesterID)
	if err != nil {
		return out, err
	}
	route, snap, err := a.buildRoute(ctx, requester, cat, pr.TotalUSD, pol)
	if err != nil {
		out.Blockers = append(out.Blockers, err.Error())
		return out, nil
	}
	for _, s := range route.Steps {
		st := Step{ID: fmt.Sprintf("preview-%d", s.Seq), Seq: s.Seq, Kind: string(s.Kind), Approver: snap.Ref(s.Approver.ID), Status: "waiting", Why: s.Why, CoversStepIDs: []string{}}
		if s.Skipped {
			st.Status = "skipped"
			sr := s.SkipReason
			st.SkipReason = &sr
		}
		if s.SubstitutedFor != nil {
			ref := snap.Ref(s.SubstitutedFor.ID)
			st.SubstitutedFor = &ref
		}
		out.Steps = append(out.Steps, st)
	}
	if rev.Term > 1 {
		out.Notes = append(out.Notes, fmt.Sprintf("Thresholds apply to the full commitment: %s over %d months, not the monthly price.", money.FormatWhole(money.USD(pr.TotalUSD)), rev.Term))
	}
	if pr.TotalUSD >= out.ThresholdAppliedUSD {
		out.Notes = append(out.Notes, fmt.Sprintf("The COO is involved from %s.", money.FormatWhole(money.USD(out.ThresholdAppliedUSD))))
	}
	if split, _, err := a.detectSplit(ctx, r, rev, cat, pol, now); err == nil && split {
		out.SplitFlag = true
		out.Notes = append(out.Notes, "This looks like part of a larger purchase split into pieces. It will be flagged to the approvers.")
	}
	summary := RequestSummary{Category: cat.dto()}
	if r.ProjectID != "" {
		if p, err := a.loadProject(ctx, r.ProjectID); err == nil {
			summary.Project = &Project{ID: p.ID, Name: p.Name, Code: p.Code, Kind: p.Kind, BudgetUSDMinor: p.BudgetUSD}
		}
	}
	out.Consequence = a.consequence(ctx, r, rev, summary)
	return out, nil
}
