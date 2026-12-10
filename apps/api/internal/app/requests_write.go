package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/revision"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/workflow"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

type RequestInput struct {
	Title              string      `json:"title"`
	Description        string      `json:"description"`
	Vendor             string      `json:"vendor"`
	CategoryID         string      `json:"category_id"`
	ProjectID          *string     `json:"project_id"`
	SiteID             *string     `json:"site_id"`
	Amount             money.Money `json:"amount"`
	AmountIsPerMonth   bool        `json:"amount_is_per_month"`
	TermMonths         int         `json:"term_months"`
	Recurring          bool        `json:"recurring"`
	RenewalDate        *string     `json:"renewal_date"`
	Sensitive          bool        `json:"-"`         // parked: only copies of an already restricted request carry it
	SensitiveAsked     bool        `json:"sensitive"` // refused: nobody may think a request is restricted when it is not
	AfterTheFact       bool        `json:"after_the_fact"`
	AfterTheFactReason *string     `json:"after_the_fact_reason"`
	NeededBy           *string     `json:"needed_by"`
	QuoteAttachmentID  *string     `json:"quote_attachment_id"`
	NoQuoteReason      *string     `json:"no_quote_reason"`
}

func (in *RequestInput) normalize() {
	in.Title = trimmed(in.Title)
	in.Vendor = trimmed(in.Vendor)
	in.Description = trimmed(in.Description)
	if in.TermMonths == 0 {
		in.TermMonths = 1
	}
	// A subscription is approved once a year, on the annual total.
	if in.Recurring && in.TermMonths <= 12 {
		in.TermMonths = 12
	}
	in.Amount.Currency = strings.ToUpper(trimmed(in.Amount.Currency))
}

func (in RequestInput) validate() []FieldError {
	var f []FieldError
	add := func(field, msg string) { f = append(f, FieldError{field, msg}) }
	if len([]rune(in.Title)) < 3 {
		add("title", "Give the request a short title")
	}
	if len([]rune(in.Title)) > 160 {
		add("title", "Keep the title under 160 characters")
	}
	if !money.ValidCurrency(in.Amount.Currency) {
		add("amount.currency", "Choose a currency")
	}
	if in.Amount.Amount < 0 {
		add("amount.amount_minor", "The amount cannot be negative")
	}
	if in.TermMonths < 1 || in.TermMonths > 120 {
		add("term_months", "Term must be between 1 and 120 months")
	}
	if in.SensitiveAsked {
		add("sensitive", "Restricting a request is parked for now, so it would be visible as normal")
	}
	if in.Recurring && in.TermMonths > 12 {
		add("term_months", "A subscription is approved one year at a time")
	}
	if in.CategoryID == "" {
		add("category_id", "Choose a category")
	}
	return f
}

func parseDate(s *string) (*time.Time, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", *s)
	if err != nil {
		return nil, Invalid("Dates look like 2026-12-31")
	}
	return &t, nil
}

type priced struct {
	Rate       money.Rate
	AmountUSD  int64
	TotalUSD   int64
	TotalLocal int64
	Month      *time.Time // month-end the rate belongs to
}

func (a *App) price(ctx context.Context, amount money.Money, perMonth bool, term int, at time.Time) (priced, error) {
	rate, month, err := a.fxRate(ctx, amount.Currency, at)
	if err != nil {
		return priced{}, err
	}
	total, err := approval.TotalCommitment(amount.Amount, perMonth, term)
	if err != nil {
		return priced{}, Invalid("That commitment is too large", FieldError{"amount.amount_minor", "That commitment is too large"})
	}
	usd, err := rate.ToUSD(amount)
	if err != nil {
		return priced{}, err
	}
	totalUSD, err := rate.ToUSD(money.Money{Amount: total, Currency: amount.Currency})
	if err != nil {
		return priced{}, err
	}
	return priced{Rate: rate, AmountUSD: usd.Amount, TotalUSD: totalUSD.Amount, TotalLocal: total, Month: month}, nil
}

// draftPrice prices a draft, which must be saveable before Finance has published a rate: it then uses the latest
// rate on file, or none, and names no month. Submitting needs the month-end rate.
func (a *App) draftPrice(ctx context.Context, amount money.Money, perMonth bool, term int, at time.Time) (priced, error) {
	pr, err := a.price(ctx, amount, perMonth, term, at)
	var p *Problem
	if !errors.As(err, &p) || p.Code != "no_fx_rate" {
		return pr, err
	}
	var onFile string
	if err := a.Q(ctx).QueryRow(ctx, `SELECT usd_per_unit::text FROM fx_rates WHERE currency=$1 ORDER BY as_of DESC LIMIT 1`, amount.Currency).Scan(&onFile); err != nil {
		if !isNoRows(err) {
			return priced{}, err
		}
		return priced{Rate: money.Rate{}}, nil
	}
	rate, err := money.ParseRate(onFile)
	if err != nil {
		return priced{}, err
	}
	total, err := approval.TotalCommitment(amount.Amount, perMonth, term)
	if err != nil {
		return priced{}, Invalid("That commitment is too large", FieldError{"amount.amount_minor", "That commitment is too large"})
	}
	usd, err := rate.ToUSD(amount)
	if err != nil {
		return priced{}, err
	}
	totalUSD, err := rate.ToUSD(money.Money{Amount: total, Currency: amount.Currency})
	if err != nil {
		return priced{}, err
	}
	return priced{Rate: rate, AmountUSD: usd.Amount, TotalUSD: totalUSD.Amount, TotalLocal: total}, nil
}

func (a *App) checkTag(ctx context.Context, cat categoryRow, projectID *string) (string, error) {
	pid := ""
	if projectID != nil {
		pid = *projectID
	}
	if pid == "" {
		if cat.RequiresTag != "" {
			msg := "Tag this request to a " + cat.RequiresTag
			return "", Invalid(msg, FieldError{"project_id", msg})
		}
		return "", nil
	}
	p, err := a.loadProject(ctx, pid)
	if err != nil {
		return "", err
	}
	if cat.RequiresTag != "" && p.Kind != cat.RequiresTag {
		msg := "This category needs a " + cat.RequiresTag
		return "", Invalid(msg, FieldError{"project_id", msg})
	}
	if p.Status != "active" {
		return "", Invalid("That project is closed", FieldError{"project_id", "That project is closed"})
	}
	return p.ID, nil
}

// CreateRequest saves a draft with its first revision.
func (a *App) CreateRequest(ctx context.Context, actor User, in RequestInput) (RequestDetail, error) {
	in.normalize()
	if f := in.validate(); len(f) > 0 {
		return RequestDetail{}, Invalid("Check the highlighted fields", f...)
	}
	var id string
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		cat, err := a.loadCategory(ctx, in.CategoryID)
		if err != nil {
			return err
		}
		if !cat.Active {
			return Invalid("That category is no longer used", FieldError{"category_id", "That category is no longer used"})
		}
		pid, err := a.checkTag(ctx, cat, in.ProjectID)
		if err != nil {
			return err
		}
		pr, err := a.draftPrice(ctx, in.Amount, in.AmountIsPerMonth, in.TermMonths, a.Clock.Now())
		if err != nil {
			return err
		}
		renewal, err := parseDate(in.RenewalDate)
		if err != nil {
			return err
		}
		needed, err := parseDate(in.NeededBy)
		if err != nil {
			return err
		}
		id = newID()
		revID := newID()
		site := actor.SiteID
		if in.SiteID != nil && *in.SiteID != "" {
			site = *in.SiteID
		}
		afterReason := ""
		if in.AfterTheFactReason != nil {
			afterReason = trimmed(*in.AfterTheFactReason)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO requests (id, requester_id, owner_id, department_id, site_id, category_id, project_id, status, sensitive, after_the_fact, after_the_fact_reason, recurring, renewal_date, needed_by, created_at, updated_at)
VALUES ($1,$2,$2,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5,NULLIF($6,'')::uuid,'draft',$7,$8,NULLIF($9,''),$10,$11,$12,$13,$13)`,
			id, actor.ID, actor.DepartmentID, site, cat.ID, pid, in.Sensitive, in.AfterTheFact, afterReason, in.Recurring, renewal, needed, a.Clock.Now()); err != nil {
			return err
		}
		quote := derefStr(in.QuoteAttachmentID)
		if err := a.claimAttachment(ctx, tx, quote, id, actor.ID); err != nil {
			return err
		}
		rev := revRow{ID: revID, RequestID: id, RevNo: 1, Title: in.Title, Description: in.Description, Vendor: in.Vendor, AmountMinor: in.Amount.Amount,
			Currency: in.Amount.Currency, FxRate: pr.Rate.Decimal(), AmountUSD: pr.AmountUSD, TotalUSD: pr.TotalUSD, Term: in.TermMonths, PerMonth: in.AmountIsPerMonth,
			NoQuoteReason: derefStr(in.NoQuoteReason), QuoteID: quote, FxMonth: monthText(pr.Month)}
		rev.Hash = revision.Hash(rev.content(cat.ID, pid))
		if err := a.insertRevision(ctx, tx, rev, actor.ID, "original", "current", nil, false); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET current_revision_id=$2 WHERE id=$1`, id, revID); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "request.created", EntityType: "request", EntityID: id, RequestID: id,
			Summary: fmt.Sprintf("%s started a draft: %s", actor.Name, in.Title),
			Data:    map[string]any{"title": in.Title, "amount_minor": in.Amount.Amount, "currency": in.Amount.Currency, "category": cat.Name}})
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func monthText(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01")
	return &s
}

func primaryRole(u User) string {
	for _, r := range []string{"coo", "finance", "it_approver", "admin", "auditor", "dept_head", "manager"} {
		if u.Has(r) {
			return r
		}
	}
	return "requester"
}

func (a *App) insertRevision(ctx context.Context, tx pgx.Tx, r revRow, createdBy, kind, status string, delta *int, ack bool) error {
	_, err := tx.Exec(ctx, `
INSERT INTO request_revisions (id, request_id, rev_no, title, description, vendor, amount_minor, currency, fx_rate, amount_usd_minor, term_months, amount_is_per_month,
  total_usd_minor, no_quote_reason, quote_attachment_id, change_reason, created_by, content_hash, kind, status, delta_bps, ack_required, created_at, fx_month)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::numeric,$10,$11,$12,$13,NULLIF($14,''),NULLIF($15,'')::uuid,$16,$17,$18,$19,$20,$21,$22,$23, CASE WHEN $24::text IS NULL THEN NULL ELSE (to_date($24,'YYYY-MM') + interval '1 month - 1 day')::date END)`,
		r.ID, r.RequestID, r.RevNo, r.Title, r.Description, r.Vendor, r.AmountMinor, r.Currency, r.FxRate, r.AmountUSD, r.Term, r.PerMonth,
		r.TotalUSD, r.NoQuoteReason, r.QuoteID, r.ChangeReason, createdBy, r.Hash, kind, status, delta, ack, a.Clock.Now(), r.FxMonth)
	return err
}

func (a *App) claimAttachment(ctx context.Context, tx pgx.Tx, attID, requestID, userID string) error {
	if attID == "" {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE attachments SET request_id=$2 WHERE id=$1 AND (request_id IS NULL OR request_id=$2) AND uploaded_by=$3`, attID, requestID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return Invalid("That quote file was not found", FieldError{"quote_attachment_id", "That quote file was not found"})
	}
	return nil
}

func (a *App) checkVersion(r reqRow, ifMatch int) error {
	if ifMatch != r.Version {
		return Stale("stale_version", fmt.Sprintf("This request is at version %d, you were looking at %d. Reload and look again.", r.Version, ifMatch))
	}
	return nil
}

func illegal(err error) error {
	return Conflict("illegal_transition", err.Error())
}

func (a *App) revisionFrozen(ctx context.Context, revID string) (bool, error) {
	var n int
	err := a.Q(ctx).QueryRow(ctx, `SELECT count(*) FROM approval_steps WHERE revision_id=$1`, revID).Scan(&n)
	return n > 0, err
}

// UpdateRequest edits a draft in place. After changes were requested the first edit opens a new revision, so what an approver saw is kept.
func (a *App) UpdateRequest(ctx context.Context, actor User, id string, ifMatch int, in RequestInput) (RequestDetail, error) {
	in.normalize()
	if f := in.validate(); len(f) > 0 {
		return RequestDetail{}, Invalid("Check the highlighted fields", f...)
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if !r.actsFor(actor.ID) {
			return Forbidden("Only the person who raised this request can edit it")
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		if _, err := workflow.Next(workflow.State(r.Status), workflow.Edit, workflow.Facts{}); err != nil {
			return illegal(err)
		}
		cat, err := a.loadCategory(ctx, in.CategoryID)
		if err != nil {
			return err
		}
		pid, err := a.checkTag(ctx, cat, in.ProjectID)
		if err != nil {
			return err
		}
		pr, err := a.draftPrice(ctx, in.Amount, in.AmountIsPerMonth, in.TermMonths, a.Clock.Now())
		if err != nil {
			return err
		}
		renewal, err := parseDate(in.RenewalDate)
		if err != nil {
			return err
		}
		needed, err := parseDate(in.NeededBy)
		if err != nil {
			return err
		}
		cur, err := a.loadRevision(ctx, r.CurrentRev)
		if err != nil {
			return err
		}
		quote := derefStr(in.QuoteAttachmentID)
		if err := a.claimAttachment(ctx, tx, quote, r.ID, actor.ID); err != nil {
			return err
		}
		next := revRow{ID: cur.ID, RequestID: r.ID, RevNo: cur.RevNo, Title: in.Title, Description: in.Description, Vendor: in.Vendor, AmountMinor: in.Amount.Amount,
			Currency: in.Amount.Currency, FxRate: pr.Rate.Decimal(), AmountUSD: pr.AmountUSD, TotalUSD: pr.TotalUSD, Term: in.TermMonths, PerMonth: in.AmountIsPerMonth,
			NoQuoteReason: derefStr(in.NoQuoteReason), QuoteID: quote, FxMonth: monthText(pr.Month)}
		next.Hash = revision.Hash(next.content(cat.ID, pid))
		frozen, err := a.revisionFrozen(ctx, cur.ID)
		if err != nil {
			return err
		}
		afterReason := derefStr(in.AfterTheFactReason)
		if frozen {
			next.ID, next.RevNo = newID(), cur.RevNo+1
			next.ChangeReason = "Edited after changes were requested"
			if err := a.insertRevision(ctx, tx, next, actor.ID, "edit", "current", nil, false); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='superseded' WHERE id=$1`, cur.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE requests SET current_revision_id=$2 WHERE id=$1`, r.ID, next.ID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `
UPDATE request_revisions SET title=$2, description=$3, vendor=$4, amount_minor=$5, currency=$6, fx_rate=$7::numeric, amount_usd_minor=$8, term_months=$9,
  amount_is_per_month=$10, total_usd_minor=$11, no_quote_reason=NULLIF($12,''), quote_attachment_id=NULLIF($13,'')::uuid, content_hash=$14, fx_month=$15::date WHERE id=$1`,
				cur.ID, next.Title, next.Description, next.Vendor, next.AmountMinor, next.Currency, next.FxRate, next.AmountUSD, next.Term, next.PerMonth,
				next.TotalUSD, next.NoQuoteReason, next.QuoteID, next.Hash, pr.Month); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
UPDATE requests SET category_id=$2, project_id=NULLIF($3,'')::uuid, after_the_fact=$4, after_the_fact_reason=NULLIF($5,''), recurring=$6, renewal_date=$7,
  needed_by=$8, site_id=COALESCE(NULLIF($9,'')::uuid, site_id), version=version+1, updated_at=now() WHERE id=$1`,
			r.ID, cat.ID, pid, in.AfterTheFact, afterReason, in.Recurring, renewal, needed, derefStr(in.SiteID)); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "request.edited", EntityType: "request", EntityID: r.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s edited %s", actor.Name, r.Number),
			Data: map[string]any{"title": in.Title, "amount_minor": in.Amount.Amount, "currency": in.Amount.Currency, "new_revision": frozen,
				"from_status": r.Status}})
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

func (a *App) requestRef(r reqRow, rev revRow, actorID, onBehalf string, pv int) cloudevent.RequestRef {
	return cloudevent.RequestRef{RequestID: r.ID, Number: r.Number, RevisionID: rev.ID, RevisionHash: rev.Hash, ActorID: actorID, OnBehalfOf: onBehalf,
		TotalUSDMinor: rev.TotalUSD, PolicyVersion: pv}
}

// routingRequester is whose reporting line a request is routed through: the requester, or after a leaver handover the
// owner, so the approvers are the owner's managers and never the owner themselves.
func (a *App) routingRequester(ctx context.Context, r reqRow) (User, error) {
	if r.OwnerID != "" && r.OwnerID != r.RequesterID {
		if o, err := a.UserByID(ctx, r.OwnerID); err == nil && o.Active {
			return o, nil
		}
	}
	return a.UserByID(ctx, r.RequesterID)
}

func (a *App) buildRoute(ctx context.Context, requester User, cat categoryRow, totalUSD int64, pol policyRow) (approval.Route, *Snapshot, error) {
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return approval.Route{}, nil, err
	}
	in := approval.RouteInput{Requester: requester.Person(), Directory: snap, IsIT: cat.IsIT, IsTravel: cat.travel(), TotalUSDMinor: totalUSD, Policy: pol.Config}
	if u, ok := snap.First("coo"); ok {
		in.COO = u.Person()
	}
	if u, ok, err := a.headOfFinance(ctx, snap); err != nil {
		return approval.Route{}, nil, err
	} else if ok {
		in.Fallback = u.Person()
	}
	route, err := approval.BuildRoute(in)
	if err != nil {
		return route, snap, Unprocessable("no_route", "Nobody can approve this request yet: "+err.Error()+". Ask an administrator to fix the reporting line.")
	}
	return route, snap, nil
}

// Submit routes the request under the policy in force now, locks the exchange rate and the revision, and activates the first step.
func (a *App) Submit(ctx context.Context, actor User, id string, ifMatch int) (RequestDetail, error) {
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if !r.actsFor(actor.ID) {
			return Forbidden("Only the person who raised this request can submit it")
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		res, err := workflow.Next(workflow.State(r.Status), workflow.Submit, workflow.Facts{})
		if err != nil {
			return illegal(err)
		}
		if r.ReplacesID != "" {
			old, err := a.loadRequestRow(ctx, r.ReplacesID)
			if err != nil {
				return err
			}
			if old.Status == string(workflow.Paid) || old.Status == string(workflow.Closed) {
				return Conflict("replaced_request_settled", old.Number+" is already paid, so this cannot replace it. Raise a request for the extra amount only.")
			}
		}
		cat, err := a.loadCategory(ctx, r.CategoryID)
		if err != nil {
			return err
		}
		rev, err := a.loadRevision(ctx, r.CurrentRev)
		if err != nil {
			return err
		}
		if f := a.submitProblems(ctx, r, rev, cat); len(f) > 0 {
			code := "validation"
			for _, x := range f {
				if x.Field == "no_quote_reason" {
					code = "quote_or_reason_required"
				}
			}
			p := Invalid(f[0].Message, f...)
			p.Code = code
			return p
		}
		if r.ProjectID != "" {
			if _, err := a.loadProject(ctx, r.ProjectID); err != nil {
				return err
			}
		}
		pol, err := a.currentPolicy(ctx)
		if err != nil {
			return err
		}
		now := a.Clock.Now()
		if r.Recurring && rev.Term < 12 { // a draft written before subscriptions were annual
			rev.Term = 12
			if _, err := tx.Exec(ctx, `UPDATE request_revisions SET term_months=12 WHERE id=$1`, rev.ID); err != nil {
				return err
			}
		}
		if r.Recurring && r.RenewalDate == nil {
			if _, err := tx.Exec(ctx, `UPDATE requests SET renewal_date=$2 WHERE id=$1`, r.ID, now.AddDate(1, 0, 0)); err != nil {
				return err
			}
		}
		pr, err := a.price(ctx, rev.Money(), rev.PerMonth, rev.Term, now)
		if err != nil {
			return err
		}
		rev.FxRate, rev.AmountUSD, rev.TotalUSD = pr.Rate.Decimal(), pr.AmountUSD, pr.TotalUSD
		rev.Hash = revision.Hash(rev.content(r.CategoryID, r.ProjectID))
		if _, err := tx.Exec(ctx, `UPDATE request_revisions SET fx_rate=$2::numeric, amount_usd_minor=$3, total_usd_minor=$4, content_hash=$5, fx_month=$6::date WHERE id=$1`,
			rev.ID, rev.FxRate, rev.AmountUSD, rev.TotalUSD, rev.Hash, pr.Month); err != nil {
			return err
		}
		requester, err := a.routingRequester(ctx, r)
		if err != nil {
			return err
		}
		route, snap, err := a.buildRoute(ctx, requester, cat, rev.TotalUSD, pol)
		if err != nil {
			return err
		}
		split, related, err := a.detectSplit(ctx, r, rev, cat, pol, now)
		if err != nil {
			return err
		}
		afterFact := r.AfterTheFact
		if r.NeededBy != nil && r.NeededBy.Before(now.Truncate(24*time.Hour)) {
			afterFact = true
		}
		// earlier steps (from a request sent back for changes) are history now
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='superseded' WHERE request_id=$1 AND status IN ('waiting','pending')`, r.ID); err != nil {
			return err
		}
		stepIDs, err := a.insertSteps(ctx, tx, r.ID, rev.ID, route, pol, snap, now)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE requests SET status=$2, version=version+1, policy_version=$3, split_flag=$4, split_of_request_ids=$5::uuid[], after_the_fact=$6,
  submitted_at=COALESCE(submitted_at,$7), updated_at=$7 WHERE id=$1`, r.ID, string(res.To), pol.Version, split, related, afterFact, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='current' WHERE id=$1`, rev.ID); err != nil {
			return err
		}
		active := firstPending(route, stepIDs)
		routeData := make([]map[string]any, 0, len(route.Steps))
		for _, s := range route.Steps {
			routeData = append(routeData, map[string]any{"seq": s.Seq, "kind": string(s.Kind), "approver": s.Approver.Name, "skipped": s.Skipped})
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "request.submitted", EntityType: "request", EntityID: r.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s submitted %s for %s", actor.Name, r.Number, money.Format(money.Money{Amount: rev.TotalUSD, Currency: "USD"})),
			Data: map[string]any{"total_usd_minor": rev.TotalUSD, "policy_version": pol.Version, "revision_hash": rev.Hash, "route": routeData,
				"fx_rate": rev.FxRate, "split_flag": split, "after_the_fact": afterFact, "threshold_usd_minor": route.ThresholdUSDMinor}}); err != nil {
			return err
		}
		ref := a.requestRef(r, rev, actor.ID, "", pol.Version)
		if err := a.emit(ctx, tx, cloudevent.RequestSubmitted, r.ID, ref); err != nil {
			return err
		}
		if active != nil {
			if err := a.emitStepActivated(ctx, tx, r, rev, *active, pol); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

func (a *App) submitProblems(ctx context.Context, r reqRow, rev revRow, cat categoryRow) []FieldError {
	var f []FieldError
	if rev.AmountMinor <= 0 {
		f = append(f, FieldError{"amount.amount_minor", "Enter the amount before submitting"})
	}
	if len([]rune(rev.Title)) < 3 {
		f = append(f, FieldError{"title", "Give the request a short title"})
	}
	if r.Recurring && rev.Term > 12 {
		f = append(f, FieldError{"term_months", "A subscription is approved one year at a time"})
	}
	if cat.RequiresTag != "" && r.ProjectID == "" {
		f = append(f, FieldError{"project_id", "Tag this request to a " + cat.RequiresTag})
	}
	if rev.QuoteID == "" && trimmed(rev.NoQuoteReason) == "" {
		f = append(f, FieldError{"no_quote_reason", "Attach the quote, or say why there is none"})
	}
	if r.AfterTheFact && trimmed(r.AfterTheFactReason) == "" {
		f = append(f, FieldError{"after_the_fact_reason", "Say why the spend happened before approval"})
	}
	return f
}

func (a *App) detectSplit(ctx context.Context, r reqRow, rev revRow, cat categoryRow, pol policyRow, now time.Time) (bool, []string, error) {
	rows, err := a.Q(ctx).Query(ctx, `
SELECT f.id::text, f.requester_id::text, f.vendor, f.category_id::text, COALESCE(f.project_id::text,''), f.total_usd_minor, f.submitted_at, f.status
FROM request_facts f
WHERE f.requester_id=$1 AND f.id<>$2 AND f.submitted_at IS NOT NULL AND f.submitted_at >= $3`, r.RequesterID, r.ID, now.Add(-time.Duration(pol.Config.SplitWindowDays+1)*24*time.Hour))
	if err != nil {
		return false, nil, err
	}
	defer rows.Close()
	var hist []approval.Prior
	for rows.Next() {
		var p approval.Prior
		var status string
		var at *time.Time
		if err := rows.Scan(&p.ID, &p.RequesterID, &p.Vendor, &p.CategoryID, &p.ProjectID, &p.TotalUSDMinor, &at, &status); err != nil {
			return false, nil, err
		}
		if at != nil {
			p.SubmittedAt = *at
		}
		p.Live = status != "rejected" && status != "withdrawn" && status != "cancelled" && status != "draft"
		hist = append(hist, p)
	}
	flag, related := approval.DetectSplit(approval.SplitInput{RequesterID: r.RequesterID, Vendor: rev.Vendor, CategoryID: cat.ID, ProjectID: r.ProjectID,
		TotalUSDMinor: rev.TotalUSD, At: now, ThresholdUSD: pol.Config.Threshold(cat.travel()), WindowDays: pol.Config.SplitWindowDays, History: hist})
	if related == nil {
		related = []string{}
	}
	return flag, related, rows.Err()
}

type stepInfo struct {
	ID   string
	Step approval.Step
}

func (a *App) insertSteps(ctx context.Context, tx pgx.Tx, requestID, revID string, route approval.Route, pol policyRow, snap *Snapshot, now time.Time) ([]stepInfo, error) {
	infos := make([]stepInfo, len(route.Steps))
	pendingDone := false
	for i, s := range route.Steps {
		infos[i] = stepInfo{ID: newID(), Step: s}
	}
	for i, s := range route.Steps {
		status := "waiting"
		var activated, due *time.Time
		switch {
		case s.Skipped:
			status = "skipped"
		case !pendingDone:
			status = "pending"
			pendingDone = true
			t := now
			d := now.Add(time.Duration(pol.Config.EscalationHours) * time.Hour)
			activated, due = &t, &d
		}
		covers := []string{}
		if !s.Skipped {
			for j, o := range route.Steps {
				if o.Skipped && o.CoveredBySeq == s.Seq {
					covers = append(covers, infos[j].ID)
				}
			}
		}
		sub := ""
		if s.SubstitutedFor != nil {
			sub = s.SubstitutedFor.ID
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO approval_steps (id, request_id, revision_id, seq, kind, approver_id, status, skip_reason, covers_step_ids, why, substituted_for, activated_at, due_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9::uuid[],$10,NULLIF($11,'')::uuid,$12,$13)`,
			infos[i].ID, requestID, revID, s.Seq, string(s.Kind), s.Approver.ID, status, s.SkipReason, covers, s.Why, sub, activated, due); err != nil {
			return nil, err
		}
	}
	return infos, nil
}

func firstPending(route approval.Route, infos []stepInfo) *stepInfo {
	for i, s := range route.Steps {
		if !s.Skipped {
			return &infos[i]
		}
	}
	return nil
}

func (a *App) emitStepActivated(ctx context.Context, tx pgx.Tx, r reqRow, rev revRow, st stepInfo, pol policyRow) error {
	due := a.Clock.Now().Add(time.Duration(pol.Config.EscalationHours) * time.Hour)
	return a.emit(ctx, tx, cloudevent.StepActivated, r.ID, cloudevent.StepPayload{
		RequestRef: a.requestRef(r, rev, "", "", pol.Version),
		StepID:     st.ID, Kind: string(st.Step.Kind), ApproverID: st.Step.Approver.ID, DueAt: due})
}

// Withdraw lets the requester pull a request that is not yet approved.
func (a *App) Withdraw(ctx context.Context, actor User, id string, ifMatch int, reason string) (RequestDetail, error) {
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, id)
		if err != nil {
			return err
		}
		if !r.actsFor(actor.ID) {
			return Forbidden("Only the person who raised this request can withdraw it")
		}
		if err := a.checkVersion(r, ifMatch); err != nil {
			return err
		}
		res, err := workflow.Next(workflow.State(r.Status), workflow.Withdraw, workflow.Facts{})
		if err != nil {
			return illegal(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='superseded' WHERE request_id=$1 AND status IN ('waiting','pending')`, r.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, withdrawn_reason=NULLIF($3,''), version=version+1, updated_at=$4 WHERE id=$1`, r.ID, string(res.To), trimmed(reason), a.Clock.Now()); err != nil {
			return err
		}
		rev, err := a.loadRevision(ctx, r.CurrentRev)
		if err != nil {
			return err
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "request.withdrawn", EntityType: "request", EntityID: r.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s withdrew %s", actor.Name, r.Number), Data: map[string]any{"reason": trimmed(reason), "from_status": r.Status}}); err != nil {
			return err
		}
		return a.emitWorkflow(ctx, tx, r, rev, actor.ID, "", res)
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, id)
}

// emitWorkflow publishes the effects the state machine names that have no richer payload of their own.
func (a *App) emitWorkflow(ctx context.Context, tx pgx.Tx, r reqRow, rev revRow, actorID, onBehalf string, res workflow.Result) error {
	pv := 0
	if r.PolicyVersion != nil {
		pv = *r.PolicyVersion
	}
	for _, e := range res.Effects {
		var typ string
		switch e {
		case workflow.EvWithdrawn:
			typ = "com.orvane.preflight.request.withdrawn.v1"
		case workflow.EvCancelled:
			typ = "com.orvane.preflight.request.cancelled.v1"
		case workflow.EvClosed:
			typ = "com.orvane.preflight.request.closed.v1"
		default:
			continue
		}
		if err := a.emit(ctx, tx, typ, r.ID, a.requestRef(r, rev, actorID, onBehalf, pv)); err != nil {
			return err
		}
	}
	return nil
}

// Clone starts a new draft from a rejected, withdrawn or cancelled request.
func (a *App) Clone(ctx context.Context, actor User, id string) (RequestDetail, error) {
	r, err := a.loadRequestRow(ctx, id)
	if err != nil {
		return RequestDetail{}, err
	}
	if !r.actsFor(actor.ID) {
		return RequestDetail{}, Forbidden("Only the person who raised this request can start a copy")
	}
	switch r.Status {
	case "rejected", "withdrawn", "cancelled", "closed", "paid":
	default:
		return RequestDetail{}, Conflict("illegal_transition", "Only finished requests can be copied")
	}
	rev, err := a.loadRevision(ctx, firstNonEmpty(r.ApprovedRev, r.CurrentRev))
	if err != nil {
		return RequestDetail{}, err
	}
	in := RequestInput{Title: rev.Title, Description: rev.Description, Vendor: rev.Vendor, CategoryID: r.CategoryID, Amount: rev.Money(), AmountIsPerMonth: rev.PerMonth,
		TermMonths: rev.Term, Recurring: r.Recurring, Sensitive: r.Sensitive}
	if r.ProjectID != "" {
		in.ProjectID = &r.ProjectID
	}
	return a.CreateRequest(ctx, actor, in)
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
