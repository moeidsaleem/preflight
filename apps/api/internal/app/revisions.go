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

// Revise records "quotes do change" after approval, in one direction only: a lower figure is accepted and kept.
// Anything higher, a longer term or a different description needs a new request linked to this one (FollowUp).
func (a *App) Revise(ctx context.Context, actor User, id string, ifMatch int, in RevisionInput) (RequestDetail, error) {
	in.Amount.Currency = strings.ToUpper(trimmed(in.Amount.Currency))
	if len(trimmed(in.ChangeReason)) < 3 {
		return RequestDetail{}, Invalid("Say why the quote changed", FieldError{"change_reason", "Say why the quote changed"})
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if !r.actsFor(actor.ID) {
			return Forbidden("Only the person who raised this request can revise it")
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		res, err := workflow.Next(workflow.State(r.Status), workflow.Revise, workflow.Facts{})
		if err != nil {
			return Conflict("illegal_transition", fmt.Sprintf("A request that is %s cannot be revised", strings.ReplaceAll(r.Status, "_", " ")))
		}
		appr, err := a.loadRevision(ctx, r.ApprovedRev)
		if err != nil {
			return err
		}
		if in.Amount.Currency != appr.Currency {
			return Invalid("The currency cannot change after approval. Raise a new request.", FieldError{"amount.currency", "Keep " + appr.Currency})
		}
		if in.Amount.Amount <= 0 {
			return Invalid("Enter the new amount", FieldError{"amount.amount_minor", "Enter the new amount"})
		}
		perMonth := appr.PerMonth
		if in.AmountIsPerMonth != nil {
			perMonth = *in.AmountIsPerMonth
		}
		term := in.TermMonths
		if term == 0 || r.Recurring {
			term = appr.Term
		}
		rate, err := money.ParseRate(appr.FxRate) // the rate locked at approval never moves
		if err != nil {
			return err
		}
		total, err := approval.TotalCommitment(in.Amount.Amount, perMonth, term)
		if err != nil {
			return Invalid("That commitment is too large")
		}
		approvedTotal, err := approval.TotalCommitment(appr.AmountMinor, appr.PerMonth, appr.Term)
		if err != nil {
			return err
		}
		usd, _ := rate.ToUSD(in.Amount)
		totalUSD, _ := rate.ToUSD(money.Money{Amount: total, Currency: appr.Currency})
		class, bps := revision.Classify(approvedTotal, total)
		descChanged := in.Description != nil && trimmed(*in.Description) != appr.Description
		quoteChanged := in.QuoteAttachmentID != nil && *in.QuoteAttachmentID != "" && *in.QuoteAttachmentID != appr.QuoteID
		if class == revision.Increased || term > appr.Term || descChanged {
			return Conflict("new_request_required", "Once approved, it is approved. A higher amount, a longer term or a different description needs a new request linked to this one.")
		}
		if class == revision.Unchanged && term == appr.Term && !quoteChanged {
			return Unprocessable("nothing_changed", "The amount and term are the same as the approved ones.")
		}
		var maxNo int
		if err := tx.QueryRow(ctx, `SELECT max(rev_no) FROM request_revisions WHERE request_id=$1`, r.ID).Scan(&maxNo); err != nil {
			return err
		}
		next := appr
		next.ID, next.RevNo = newID(), maxNo+1
		next.AmountMinor, next.Term, next.PerMonth = in.Amount.Amount, term, perMonth
		next.AmountUSD, next.TotalUSD = usd.Amount, totalUSD.Amount
		next.ChangeReason = trimmed(in.ChangeReason)
		if quoteChanged {
			if err := a.claimAttachment(ctx, tx, *in.QuoteAttachmentID, r.ID, actor.ID); err != nil {
				return err
			}
			next.QuoteID = *in.QuoteAttachmentID
		}
		next.Hash = revision.Hash(next.content(r.CategoryID, r.ProjectID))
		delta := int(bps)
		kind, action := "decrease", "request.revised"
		if class == revision.Unchanged {
			kind = "edit"
			if quoteChanged {
				action = "request.quote_replaced"
			}
		}
		if err := a.insertRevision(ctx, tx, next, actor.ID, kind, "current", &delta, false); err != nil {
			return err
		}
		now := a.Clock.Now()
		if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='superseded' WHERE id=$1`, appr.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, current_revision_id=$3, approved_revision_id=$3, version=version+1, updated_at=$4 WHERE id=$1`, r.ID, string(res.To), next.ID, now); err != nil {
			return err
		}
		if err := a.recordApprovalRate(ctx, tx, next); err != nil {
			return err
		}
		pv := 0
		if r.PolicyVersion != nil {
			pv = *r.PolicyVersion
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: action, EntityType: "request", EntityID: r.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s revised %s from %s to %s (%s)", actor.Name, r.Number, money.FormatWhole(money.USD(appr.TotalUSD)), money.FormatWhole(money.USD(next.TotalUSD)), classLabel(class)),
			Data: map[string]any{"from_rev": appr.RevNo, "to_rev": next.RevNo, "classification": string(class), "delta_bps": bps, "from_total_usd_minor": appr.TotalUSD,
				"to_total_usd_minor": next.TotalUSD, "reason": next.ChangeReason, "revision_hash": next.Hash,
				"from_quote": appr.QuoteID, "to_quote": next.QuoteID}}); err != nil {
			return err
		}
		ref := a.requestRef(r, next, actor.ID, "", pv)
		return a.emit(ctx, tx, cloudevent.AmountRevised, r.ID, cloudevent.RevisedPayload{RequestRef: ref, FromRev: appr.RevNo, ToRev: next.RevNo, Classification: string(class), DeltaPct: float64(bps) / 100})
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

func classLabel(c revision.Class) string {
	if c == revision.Decreased {
		return "decrease, recorded"
	}
	return "new quote at the same amount, recorded"
}

// hasOpenFollowUp: one linked replacement at a time.
func (a *App) hasOpenFollowUp(ctx context.Context, id string) bool {
	var ok bool
	_ = a.Q(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM requests WHERE replaces_request_id=$1 AND status NOT IN ('rejected','withdrawn','cancelled'))`, id).Scan(&ok)
	return ok
}

// FollowUp starts the new request that a higher figure needs. It is a draft copy linked to the old one; the old
// approval stands until the new one is approved, and is then marked replaced.
func (a *App) FollowUp(ctx context.Context, actor User, id string) (RequestDetail, error) {
	var newReq string
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if !r.actsFor(actor.ID) {
			return Forbidden("Only the person who raised this request can raise the new one")
		}
		if _, ok := workflow.Lookup(workflow.State(r.Status), workflow.Replace); !ok {
			return Conflict("illegal_transition", "Only an approved request that has not been paid can be replaced")
		}
		if a.hasOpenFollowUp(ctx, r.ID) {
			return Conflict("follow_up_exists", "A new request for this one already exists")
		}
		rev, err := a.loadRevision(ctx, r.ApprovedRev)
		if err != nil {
			return err
		}
		in := RequestInput{Title: rev.Title, Description: rev.Description, Vendor: rev.Vendor, CategoryID: r.CategoryID, Amount: rev.Money(), AmountIsPerMonth: rev.PerMonth,
			TermMonths: rev.Term, Recurring: r.Recurring, Sensitive: r.Sensitive}
		if r.Recurring && in.TermMonths > 12 {
			in.TermMonths = 12
		}
		if r.ProjectID != "" {
			if p, err := a.loadProject(ctx, r.ProjectID); err == nil && p.Status == "active" {
				in.ProjectID = &r.ProjectID
			}
		}
		d, err := a.CreateRequest(ctx, actor, in)
		if err != nil {
			return err
		}
		newReq = d.ID
		if _, err := tx.Exec(ctx, `UPDATE requests SET replaces_request_id=$2 WHERE id=$1`, d.ID, r.ID); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "request.follow_up_started", EntityType: "request", EntityID: d.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s started %s to replace %s", actor.Name, d.Number, r.Number), Data: map[string]any{"new_request": d.Number}})
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, newReq)
}

// replaceOld runs inside the final approval of a follow-up, so the same spend is never counted twice.
func (a *App) replaceOld(ctx context.Context, tx pgx.Tx, actor User, next reqRow) error {
	old, err := a.lockRequest(ctx, next.ReplacesID)
	if err != nil {
		return err
	}
	res, err := workflow.Next(workflow.State(old.Status), workflow.Replace, workflow.Facts{})
	if err != nil {
		return nil // already cancelled, or paid in the meantime: both stand as they are
	}
	why := "Replaced by " + next.Number
	if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, cancelled_reason=$3, version=version+1, updated_at=$4 WHERE id=$1`, old.ID, string(res.To), why, a.Clock.Now()); err != nil {
		return err
	}
	if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "request.replaced", EntityType: "request", EntityID: old.ID, RequestID: old.ID,
		Summary: fmt.Sprintf("%s is replaced by %s, which was approved", old.Number, next.Number), Data: map[string]any{"replaced_by": next.Number, "from_status": old.Status}}); err != nil {
		return err
	}
	rev, err := a.loadRevision(ctx, old.ApprovedRev)
	if err != nil {
		return err
	}
	return a.emitWorkflow(ctx, tx, old, rev, actor.ID, "", res)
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
	if err := a.auditCoverReads(ctx, viewer, "diff", id); err != nil {
		return RevisionDiff{}, err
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
	class, bps := revision.Classify(f.TotalUSD, t.TotalUSD)
	d.Classification = string(class)
	d.DeltaPct = float64(bps) / 100
	return d, nil
}
