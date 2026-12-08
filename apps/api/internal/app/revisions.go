package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/revision"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/workflow"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

type RevisionInput struct {
	Amount            money.Money `json:"amount"`
	AmountIsPerMonth  *bool       `json:"amount_is_per_month"`
	TermMonths        int         `json:"term_months"`
	ChangeReason      string      `json:"change_reason"`
	QuoteAttachmentID *string     `json:"quote_attachment_id"`
	Description       *string     `json:"description"`
}

// Revise handles "quotes do change" after approval. The approved amount stays locked: the new figure is a revision
// that is only accepted by Finance (small increase), by the approvers again (large increase), or at once (decrease).
func (a *App) Revise(ctx context.Context, actor User, id string, ifMatch int, in RevisionInput) (RequestDetail, error) {
	in.Amount.Currency = strings.ToUpper(trimmed(in.Amount.Currency))
	if len(trimmed(in.ChangeReason)) < 3 {
		return RequestDetail{}, Invalid("Say why the quote changed", FieldError{"change_reason", "Say why the quote changed"})
	}
	if in.TermMonths == 0 {
		in.TermMonths = 1
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if r.RequesterID != actor.ID {
			return Forbidden("Only the person who raised this request can revise it")
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		if _, ok := workflow.Lookup(workflow.State(r.Status), workflow.Revise); !ok {
			return Conflict("illegal_transition", fmt.Sprintf("A request that is %s cannot be revised", strings.ReplaceAll(r.Status, "_", " ")))
		}
		appr, err := a.loadRevision(ctx, r.ApprovedRev)
		if err != nil {
			return err
		}
		if in.Amount.Currency != appr.Currency {
			return Invalid("The currency cannot change after approval. Withdraw and raise a new request.", FieldError{"amount.currency", "Keep " + appr.Currency})
		}
		if in.Amount.Amount <= 0 {
			return Invalid("Enter the new amount", FieldError{"amount.amount_minor", "Enter the new amount"})
		}
		perMonth := appr.PerMonth
		if in.AmountIsPerMonth != nil {
			perMonth = *in.AmountIsPerMonth
		}
		rate, err := money.ParseRate(appr.FxRate) // the rate locked at approval never moves
		if err != nil {
			return err
		}
		total, err := approval.TotalCommitment(in.Amount.Amount, perMonth, in.TermMonths)
		if err != nil {
			return Invalid("That commitment is too large")
		}
		usd, _ := rate.ToUSD(in.Amount)
		totalUSD, _ := rate.ToUSD(money.Money{Amount: total, Currency: appr.Currency})
		pol := policyRow{Config: a.policyForRequest(ctx, r)}
		if r.PolicyVersion != nil {
			pol.Version = *r.PolicyVersion
		}
		class, bps := revision.Classify(appr.TotalUSD, totalUSD.Amount, pol.Config.RevisionTolerancePct)
		if class == revision.Unchanged && in.Amount.Amount == appr.AmountMinor && in.TermMonths == appr.Term {
			return Unprocessable("nothing_changed", "The amount and term are the same as the approved ones.")
		}
		res, err := workflow.Next(workflow.State(r.Status), workflow.Revise, workflow.Facts{Revision: class.Guard()})
		if err != nil {
			return illegal(err)
		}
		var maxNo int
		if err := tx.QueryRow(ctx, `SELECT max(rev_no) FROM request_revisions WHERE request_id=$1`, r.ID).Scan(&maxNo); err != nil {
			return err
		}
		next := appr
		next.ID, next.RevNo = newID(), maxNo+1
		next.AmountMinor, next.Term, next.PerMonth = in.Amount.Amount, in.TermMonths, perMonth
		next.AmountUSD, next.TotalUSD = usd.Amount, totalUSD.Amount
		next.ChangeReason = trimmed(in.ChangeReason)
		if in.Description != nil {
			next.Description = trimmed(*in.Description)
		}
		if in.QuoteAttachmentID != nil && *in.QuoteAttachmentID != "" {
			if err := a.claimAttachment(ctx, tx, *in.QuoteAttachmentID, r.ID, actor.ID); err != nil {
				return err
			}
			next.QuoteID = *in.QuoteAttachmentID
		}
		next.Hash = revision.Hash(next.content(r.CategoryID, r.ProjectID))
		delta := int(bps)
		kind, status := "decrease", "current"
		switch class {
		case revision.WithinTolerance:
			kind, status = "within_tolerance", "pending_ack"
		case revision.AboveTolerance:
			kind, status = "above_tolerance", "pending_approval"
		}
		if err := a.insertRevision(ctx, tx, next, actor.ID, kind, status, &delta, class == revision.WithinTolerance); err != nil {
			return err
		}
		now := a.Clock.Now()
		var activate *stepInfo
		switch class {
		case revision.Decreased, revision.Unchanged:
			if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='superseded' WHERE id=$1`, appr.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE requests SET current_revision_id=$2, approved_revision_id=$2, version=version+1, updated_at=$3 WHERE id=$1`, r.ID, next.ID, now); err != nil {
				return err
			}
		case revision.WithinTolerance:
			if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, current_revision_id=$3, version=version+1, updated_at=$4 WHERE id=$1`, r.ID, string(res.To), next.ID, now); err != nil {
				return err
			}
		default:
			requester, err := a.UserByID(ctx, r.RequesterID)
			if err != nil {
				return err
			}
			cat, err := a.loadCategory(ctx, r.CategoryID)
			if err != nil {
				return err
			}
			route, snap, err := a.buildRoute(ctx, requester, cat, next.TotalUSD, pol)
			if err != nil {
				return err
			}
			infos, err := a.insertSteps(ctx, tx, r.ID, next.ID, route, pol, snap, now)
			if err != nil {
				return err
			}
			activate = firstPending(route, infos)
			if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, current_revision_id=$3, version=version+1, updated_at=$4 WHERE id=$1`, r.ID, string(res.To), next.ID, now); err != nil {
				return err
			}
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "request.revised", EntityType: "request", EntityID: r.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s revised %s from %s to %s (%s)", actor.Name, r.Number, money.FormatWhole(money.USD(appr.TotalUSD)), money.FormatWhole(money.USD(next.TotalUSD)), classLabel(class)),
			Data: map[string]any{"from_rev": appr.RevNo, "to_rev": next.RevNo, "classification": string(class), "delta_bps": bps, "from_total_usd_minor": appr.TotalUSD,
				"to_total_usd_minor": next.TotalUSD, "reason": next.ChangeReason, "revision_hash": next.Hash}}); err != nil {
			return err
		}
		ref := a.requestRef(r, next, actor.ID, "", pol.Version)
		if err := a.emit(ctx, tx, cloudevent.AmountRevised, r.ID, cloudevent.RevisedPayload{RequestRef: ref, FromRev: appr.RevNo, ToRev: next.RevNo, Classification: string(class), DeltaPct: float64(bps) / 100}); err != nil {
			return err
		}
		if activate != nil {
			return a.emitStepActivated(ctx, tx, r, next, *activate, pol)
		}
		return nil
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

func classLabel(c revision.Class) string {
	switch c {
	case revision.WithinTolerance:
		return "within tolerance, Finance to acknowledge"
	case revision.AboveTolerance:
		return "above tolerance, approval runs again"
	case revision.Decreased:
		return "decrease, recorded"
	}
	return string(c)
}

// Acknowledge is Finance accepting an increase within tolerance.
func (a *App) Acknowledge(ctx context.Context, actor User, id string, ifMatch int) (RequestDetail, error) {
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if !actor.Has("finance") {
			return Forbidden("Only Finance can acknowledge a revision")
		}
		if actor.ID == r.RequesterID {
			return problem(403, "self_approval", "Not allowed", "You raised this request, so you cannot acknowledge its revision.")
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		res, err := workflow.Next(workflow.State(r.Status), workflow.Acknowledge, workflow.Facts{})
		if err != nil {
			return illegal(err)
		}
		rev, err := a.loadRevision(ctx, r.CurrentRev)
		if err != nil {
			return err
		}
		if !rev.AckRequired || rev.AckAt != nil || rev.Status != "pending_ack" {
			return Conflict("illegal_transition", "This revision does not need Finance to acknowledge it")
		}
		now := a.Clock.Now()
		if _, err := tx.Exec(ctx, `UPDATE request_revisions SET ack_by=$2, ack_at=$3, status='current' WHERE id=$1`, rev.ID, actor.ID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='superseded' WHERE id=$1`, r.ApprovedRev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, approved_revision_id=current_revision_id, version=version+1, updated_at=$3 WHERE id=$1`, r.ID, string(res.To), now); err != nil {
			return err
		}
		pv := 0
		if r.PolicyVersion != nil {
			pv = *r.PolicyVersion
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "revision.acknowledged", EntityType: "request_revision", EntityID: rev.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s acknowledged the revised amount on %s (%s)", actor.Name, r.Number, money.FormatWhole(money.USD(rev.TotalUSD))),
			Data:    map[string]any{"rev_no": rev.RevNo, "total_usd_minor": rev.TotalUSD, "revision_hash": rev.Hash}}); err != nil {
			return err
		}
		return a.emit(ctx, tx, cloudevent.RequestApproved, r.ID, a.requestRef(r, rev, actor.ID, "", pv))
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

// WithdrawRevision drops a pending revision; the approved amount stands.
func (a *App) WithdrawRevision(ctx context.Context, actor User, id string, ifMatch int) (RequestDetail, error) {
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if r.RequesterID != actor.ID {
			return Forbidden("Only the person who raised this request can withdraw its revision")
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		res, err := workflow.Next(workflow.State(r.Status), workflow.WithdrawRevision, workflow.Facts{})
		if err != nil {
			return illegal(err)
		}
		now := a.Clock.Now()
		if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='withdrawn' WHERE id=$1`, r.CurrentRev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='superseded' WHERE revision_id=$1 AND status IN ('waiting','pending')`, r.CurrentRev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, current_revision_id=approved_revision_id, version=version+1, updated_at=$3 WHERE id=$1`, r.ID, string(res.To), now); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "revision.withdrawn", EntityType: "request_revision", EntityID: r.CurrentRev, RequestID: r.ID,
			Summary: fmt.Sprintf("%s withdrew the revision of %s; the approved amount stands", actor.Name, r.Number), Data: map[string]any{}})
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

// RevisionDiff compares two revisions of a request field by field.
type RevisionDiff struct {
	From           Revision `json:"from"`
	To             Revision `json:"to"`
	DeltaPct       float64  `json:"delta_pct"`
	Classification string   `json:"classification"`
	Changes        []Change `json:"changes"`
}

type Change struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

func (a *App) DiffRevisions(ctx context.Context, viewer User, id string, from, to int) (RevisionDiff, error) {
	ok, err := a.canViewRequest(ctx, viewer, id)
	if err != nil {
		return RevisionDiff{}, err
	}
	if !ok {
		return RevisionDiff{}, NotFound("request")
	}
	revs, err := a.loadRevisions(ctx, id)
	if err != nil {
		return RevisionDiff{}, err
	}
	var f, t *revRow
	for i := range revs {
		if revs[i].RevNo == from {
			f = &revs[i]
		}
		if revs[i].RevNo == to {
			t = &revs[i]
		}
	}
	if f == nil || t == nil {
		return RevisionDiff{}, NotFound("revision")
	}
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return RevisionDiff{}, err
	}
	d := RevisionDiff{From: revisionDTO(*f, snap), To: revisionDTO(*t, snap), Changes: []Change{}}
	add := func(field, b, af string) {
		if b != af {
			d.Changes = append(d.Changes, Change{field, b, af})
		}
	}
	add("title", f.Title, t.Title)
	add("vendor", f.Vendor, t.Vendor)
	add("description", f.Description, t.Description)
	add("amount", money.Format(f.Money()), money.Format(t.Money()))
	add("term_months", fmt.Sprint(f.Term), fmt.Sprint(t.Term))
	add("total_usd", money.Format(money.USD(f.TotalUSD)), money.Format(money.USD(t.TotalUSD)))
	add("fx_rate", f.FxRate, t.FxRate)
	add("quote", f.QuoteID, t.QuoteID)
	add("no_quote_reason", f.NoQuoteReason, t.NoQuoteReason)
	pol := a.policyForRequest(ctx, reqRow{})
	if r, err := a.loadRequestRow(ctx, id); err == nil {
		pol = a.policyForRequest(ctx, r)
	}
	class, bps := revision.Classify(f.TotalUSD, t.TotalUSD, pol.RevisionTolerancePct)
	d.Classification = string(class)
	d.DeltaPct = float64(bps) / 100
	return d, nil
}
