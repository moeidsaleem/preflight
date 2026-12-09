package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/workflow"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

type InvoiceInput struct {
	InvoiceRef   string       `json:"invoice_ref"`
	Amount       *money.Money `json:"invoice_amount"`
	AttachmentID *string      `json:"invoice_attachment_id"`
}

type PaymentInput struct {
	InvoiceRef   string      `json:"invoice_ref"`
	AttachmentID *string     `json:"invoice_attachment_id"`
	PaidAmount   money.Money `json:"paid_amount"`
	PaidAt       *time.Time  `json:"paid_at"`
	// AcknowledgeVariance with a reason lets Finance pay more than the approved total plus the policy tolerance.
	AcknowledgeVariance bool   `json:"acknowledge_variance"`
	VarianceReason      string `json:"variance_reason"`
}

func (a *App) requireFinance(actor User) error {
	if !actor.Has("finance") {
		return Forbidden("Only Finance can do this")
	}
	return nil
}

// RecordInvoice notes that the invoice arrived (approved to invoiced).
func (a *App) RecordInvoice(ctx context.Context, actor User, id string, ifMatch int, in InvoiceInput) (RequestDetail, error) {
	if err := a.requireFinance(actor); err != nil {
		return RequestDetail{}, err
	}
	if trimmed(in.InvoiceRef) == "" {
		return RequestDetail{}, Invalid("Enter the invoice reference", FieldError{"invoice_ref", "Enter the invoice reference"})
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		return a.recordInvoiceTx(ctx, tx, actor, r, in)
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

func (a *App) recordInvoiceTx(ctx context.Context, tx pgx.Tx, actor User, r reqRow, in InvoiceInput) error {
	res, err := workflow.Next(workflow.State(r.Status), workflow.RecordInvoice, workflow.Facts{})
	if err != nil {
		return illegal(err)
	}
	var ia *int64
	var ic *string
	if in.Amount != nil {
		ia, ic = &in.Amount.Amount, &in.Amount.Currency
	}
	if r.Status == string(workflow.Invoiced) {
		if _, err := tx.Exec(ctx, `UPDATE payments SET invoice_ref=$2, invoice_amount_minor=$3, invoice_currency=$4, invoice_attachment_id=NULLIF($5,'')::uuid
WHERE id=(SELECT id FROM payments WHERE request_id=$1 AND paid_at IS NULL ORDER BY created_at DESC LIMIT 1)`, r.ID, trimmed(in.InvoiceRef), ia, ic, derefStr(in.AttachmentID)); err != nil {
			return err
		}
	} else if _, err := tx.Exec(ctx, `INSERT INTO payments (id, request_id, invoice_attachment_id, invoice_ref, invoice_amount_minor, invoice_currency, recorded_by)
VALUES ($1,$2,NULLIF($3,'')::uuid,$4,$5,$6,$7)`, newID(), r.ID, derefStr(in.AttachmentID), trimmed(in.InvoiceRef), ia, ic, actor.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, version=version+1, updated_at=$3 WHERE id=$1`, r.ID, string(res.To), a.Clock.Now()); err != nil {
		return err
	}
	rev, err := a.loadRevision(ctx, firstNonEmpty(r.ApprovedRev, r.CurrentRev))
	if err != nil {
		return err
	}
	if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "invoice.recorded", EntityType: "request", EntityID: r.ID, RequestID: r.ID,
		Summary: fmt.Sprintf("%s recorded invoice %s on %s", actor.Name, trimmed(in.InvoiceRef), r.Number), Data: map[string]any{"invoice_ref": trimmed(in.InvoiceRef), "attachment_id": derefStr(in.AttachmentID)}}); err != nil {
		return err
	}
	pv := 0
	if r.PolicyVersion != nil {
		pv = *r.PolicyVersion
	}
	return a.emit(ctx, tx, cloudevent.InvoiceAttached, r.ID, struct {
		cloudevent.RequestRef
		AttachmentID string `json:"attachment_id"`
	}{a.requestRef(r, rev, actor.ID, "", pv), derefStr(in.AttachmentID)})
}

// MarkPaid records payment. The payer is never the requester. The paid amount may differ from the approved one and is kept as paid.
func (a *App) MarkPaid(ctx context.Context, actor User, id string, ifMatch int, in PaymentInput) (RequestDetail, error) {
	in.PaidAmount.Currency = strings.ToUpper(trimmed(in.PaidAmount.Currency))
	if err := a.requireFinance(actor); err != nil {
		return RequestDetail{}, err
	}
	if trimmed(in.InvoiceRef) == "" {
		return RequestDetail{}, Invalid("Enter the invoice reference", FieldError{"invoice_ref", "Enter the invoice reference"})
	}
	if in.PaidAmount.Amount <= 0 || !money.ValidCurrency(in.PaidAmount.Currency) {
		return RequestDetail{}, Invalid("Enter what was paid", FieldError{"paid_amount", "Enter what was paid"})
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if err := approval.CanPay(actor.ID, r.RequesterID); err != nil || actor.ID == r.OwnerID {
			return problem(http.StatusForbidden, "payer_is_requester", "Not allowed", "You raised this request, so someone else in Finance has to pay it.")
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		if r.Status == string(workflow.Approved) { // the invoice and the payment arrive together
			amt := in.PaidAmount
			if err := a.recordInvoiceTx(ctx, tx, actor, r, InvoiceInput{InvoiceRef: in.InvoiceRef, Amount: &amt, AttachmentID: in.AttachmentID}); err != nil {
				return err
			}
			r.Status = string(workflow.Invoiced)
		}
		res, err := workflow.Next(workflow.State(r.Status), workflow.MarkPaid, workflow.Facts{})
		if err != nil {
			return illegal(err)
		}
		appr, err := a.loadRevision(ctx, r.ApprovedRev)
		if err != nil {
			return err
		}
		paidAt := a.Clock.Now()
		if in.PaidAt != nil {
			paidAt = in.PaidAt.UTC()
		}
		var rate money.Rate
		if in.PaidAmount.Currency == appr.Currency {
			rate, err = money.ParseRate(appr.FxRate)
		} else {
			rate, err = a.fxRate(ctx, in.PaidAmount.Currency, paidAt)
		}
		if err != nil {
			return err
		}
		usd, err := rate.ToUSD(in.PaidAmount)
		if err != nil {
			return err
		}
		tol := int64(a.policyForRequest(ctx, r).RevisionTolerancePct)
		over := usd.Amount*100 > appr.TotalUSD*(100+tol)
		if in.PaidAmount.Currency == appr.Currency {
			total := appr.AmountMinor
			if appr.PerMonth && appr.Term > 1 {
				total *= int64(appr.Term)
			}
			over = in.PaidAmount.Amount*100 > total*(100+tol)
		}
		if over {
			if !in.AcknowledgeVariance || len(trimmed(in.VarianceReason)) < 3 {
				return Unprocessable("paid_exceeds_approved", fmt.Sprintf("This is more than %d%% above the approved amount. Raise a revision for the new figure, or acknowledge the variance and say why.", tol))
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE payments SET invoice_ref=$2, paid_amount_minor=$3, paid_currency=$4, paid_usd_minor=$5, paid_at=$6, recorded_by=$7,
  invoice_attachment_id=COALESCE(NULLIF($8,'')::uuid, invoice_attachment_id)
WHERE id=(SELECT id FROM payments WHERE request_id=$1 AND paid_at IS NULL ORDER BY created_at DESC LIMIT 1)`,
			r.ID, trimmed(in.InvoiceRef), in.PaidAmount.Amount, in.PaidAmount.Currency, usd.Amount, paidAt, actor.ID, derefStr(in.AttachmentID)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, version=version+1, updated_at=$3 WHERE id=$1`, r.ID, string(res.To), a.Clock.Now()); err != nil {
			return err
		}
		approvedTotal := appr.AmountMinor
		if appr.PerMonth && appr.Term > 1 {
			approvedTotal *= int64(appr.Term)
		}
		differs := in.PaidAmount.Currency != appr.Currency || in.PaidAmount.Amount != approvedTotal
		pv := 0
		if r.PolicyVersion != nil {
			pv = *r.PolicyVersion
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "payment.recorded", EntityType: "request", EntityID: r.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s recorded payment of %s on %s (invoice %s)", actor.Name, money.Format(in.PaidAmount), r.Number, trimmed(in.InvoiceRef)),
			Data: map[string]any{"invoice_ref": trimmed(in.InvoiceRef), "paid_amount_minor": in.PaidAmount.Amount, "paid_currency": in.PaidAmount.Currency, "paid_usd_minor": usd.Amount,
				"approved_amount_minor": approvedTotal, "approved_currency": appr.Currency, "differs_from_approved": differs,
				"variance_acknowledged": over && in.AcknowledgeVariance, "variance_reason": trimmed(in.VarianceReason)}}); err != nil {
			return err
		}
		return a.emit(ctx, tx, cloudevent.PaymentRecorded, r.ID, cloudevent.PaymentPayload{RequestRef: a.requestRef(r, appr, actor.ID, "", pv), InvoiceRef: trimmed(in.InvoiceRef), PaidUSDMinor: usd.Amount})
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

func (a *App) Close(ctx context.Context, actor User, id string, ifMatch int) (RequestDetail, error) {
	if err := a.requireFinance(actor); err != nil {
		return RequestDetail{}, err
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		res, err := workflow.Next(workflow.State(r.Status), workflow.Close, workflow.Facts{})
		if err != nil {
			return illegal(err)
		}
		now := a.Clock.Now()
		if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, closed_at=$3, version=version+1, updated_at=$3 WHERE id=$1`, r.ID, string(res.To), now); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "request.closed", EntityType: "request", EntityID: r.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s closed %s", actor.Name, r.Number), Data: map[string]any{}})
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

// Cancel stops an approved request before it is invoiced. A reason is required.
func (a *App) Cancel(ctx context.Context, actor User, id string, ifMatch int, reason string) (RequestDetail, error) {
	if err := approval.RequireReason(reason); err != nil {
		return RequestDetail{}, problem(http.StatusUnprocessableEntity, "reason_required", "A reason is required", "Say why this is being cancelled.")
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if !r.actsFor(actor.ID) && !actor.Has("finance") {
			return Forbidden("Only the requester or Finance can cancel an approved request")
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		res, err := workflow.Next(workflow.State(r.Status), workflow.Cancel, workflow.Facts{})
		if err != nil {
			return illegal(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='superseded' WHERE request_id=$1 AND status IN ('waiting','pending')`, r.ID); err != nil {
			return err
		}
		if r.Status == string(workflow.RevisionPending) {
			if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='withdrawn' WHERE id=$1`, r.CurrentRev); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, cancelled_reason=$3, current_revision_id=COALESCE(approved_revision_id, current_revision_id), version=version+1, updated_at=$4 WHERE id=$1`,
			r.ID, string(res.To), trimmed(reason), a.Clock.Now()); err != nil {
			return err
		}
		rev, err := a.loadRevision(ctx, firstNonEmpty(r.ApprovedRev, r.CurrentRev))
		if err != nil {
			return err
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "request.cancelled", EntityType: "request", EntityID: r.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s cancelled %s: %s", actor.Name, r.Number, trimmed(reason)), Data: map[string]any{"reason": trimmed(reason), "from_status": r.Status}}); err != nil {
			return err
		}
		return a.emitWorkflow(ctx, tx, r, rev, actor.ID, "", res)
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

type FinanceQueue struct {
	Counts      map[string]int   `json:"counts"`
	TotalsUSD   map[string]int64 `json:"totals_usd_minor"`
	Ageing      []AgeBucket      `json:"ageing"`
	Rows        []RequestSummary `json:"rows"`
	PendingAcks []RequestSummary `json:"pending_acknowledgements"`
}

type AgeBucket struct {
	Bucket   string `json:"bucket"`
	Count    int    `json:"count"`
	USDMinor int64  `json:"usd_minor"`
}

// FinanceQueue is "everything approved, and what has been paid and what hasn't".
func (a *App) FinanceQueue(ctx context.Context, viewer User, stage string) (FinanceQueue, error) {
	if !viewer.Has("finance") && !viewer.Has("coo") && !viewer.Has("admin") && !viewer.Has("auditor") {
		return FinanceQueue{}, Forbidden("This view is for Finance, the COO, administrators and auditors")
	}
	vis := visibleSQL(viewerOf(viewer))
	q := FinanceQueue{Counts: map[string]int{}, TotalsUSD: map[string]int64{}, Ageing: []AgeBucket{}, Rows: []RequestSummary{}, PendingAcks: []RequestSummary{}}
	rows, err := a.Q(ctx).Query(ctx, `
SELECT CASE WHEN f.status IN ('approved','revision_pending') THEN 'approved' WHEN f.status='invoiced' THEN 'invoiced' ELSE 'paid' END AS stage,
       count(*), COALESCE(sum(CASE WHEN f.status IN ('paid','closed') THEN f.paid_usd_minor ELSE f.total_usd_minor END),0)
FROM request_facts f WHERE f.status IN ('approved','revision_pending','invoiced','paid','closed') AND `+vis+` GROUP BY 1`, viewer.ID, a.Clock.Now())
	if err != nil {
		return q, err
	}
	for rows.Next() {
		var s string
		var n int
		var t int64
		if err := rows.Scan(&s, &n, &t); err != nil {
			rows.Close()
			return q, err
		}
		q.Counts[s], q.TotalsUSD[s] = n, t
	}
	rows.Close()
	for _, k := range []string{"approved", "invoiced", "paid"} {
		if _, ok := q.Counts[k]; !ok {
			q.Counts[k], q.TotalsUSD[k] = 0, 0
		}
	}
	ar, err := a.Q(ctx).Query(ctx, `
SELECT CASE WHEN age < 8 THEN '0-7d' WHEN age < 31 THEN '8-30d' WHEN age < 61 THEN '31-60d' ELSE '60d+' END, count(*), COALESCE(sum(total_usd_minor),0)
FROM (SELECT f.total_usd_minor, GREATEST(0, floor(extract(epoch FROM ($2::timestamptz - COALESCE(f.approved_at, f.submitted_at, f.created_at))) / 86400)) AS age
      FROM request_facts f WHERE f.status IN ('approved','revision_pending','invoiced') AND `+vis+`) x GROUP BY 1`, viewer.ID, a.Clock.Now())
	if err != nil {
		return q, err
	}
	have := map[string]AgeBucket{}
	for ar.Next() {
		var b AgeBucket
		if err := ar.Scan(&b.Bucket, &b.Count, &b.USDMinor); err != nil {
			ar.Close()
			return q, err
		}
		have[b.Bucket] = b
	}
	ar.Close()
	for _, b := range []string{"0-7d", "8-30d", "31-60d", "60d+"} {
		x, ok := have[b]
		if !ok {
			x = AgeBucket{Bucket: b}
		}
		q.Ageing = append(q.Ageing, x)
	}
	statuses := map[string][]string{
		"approved": {"approved", "revision_pending"}, "invoiced": {"invoiced"}, "paid": {"paid", "closed"}, "unpaid": {"approved", "revision_pending", "invoiced"},
	}
	st, ok := statuses[stage]
	if !ok {
		st = []string{"approved", "revision_pending", "invoiced", "paid", "closed"}
	}
	page, err := a.ListRequests(ctx, viewer, ListFilter{Statuses: st, Limit: 200})
	if err != nil {
		return q, err
	}
	q.Rows = page.Items
	acks, err := a.ListRequests(ctx, viewer, ListFilter{Statuses: []string{"revision_pending"}, Limit: 50})
	if err != nil {
		return q, err
	}
	for _, s := range acks.Items {
		var need bool
		if err := a.Q(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM request_revisions v JOIN requests r ON r.current_revision_id=v.id WHERE r.id=$1 AND v.status='pending_ack')`, s.ID).Scan(&need); err == nil && need {
			q.PendingAcks = append(q.PendingAcks, s)
		}
	}
	return q, nil
}
