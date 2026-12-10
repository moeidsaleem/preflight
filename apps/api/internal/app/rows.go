package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/policy"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/revision"
)

type reqRow struct {
	ID, Number, RequesterID, OwnerID, DepartmentID, SiteID, CategoryID, ProjectID string
	Status                                                                        string
	Version                                                                       int
	CurrentRev, ApprovedRev                                                       string
	Sensitive, AfterTheFact, SplitFlag, Recurring                                 bool
	SplitOf                                                                       []string
	RenewalDate                                                                   *time.Time
	RenewsID, RenewalRequestID                                                    string
	RenewalLeadDays                                                               int
	PolicyVersion                                                                 *int
	NeededBy                                                                      *time.Time
	SubmittedAt, ApprovedAt                                                       *time.Time
	AfterTheFactReason, RejectionReason                                           string
	ReplacesID                                                                    string
}

const reqCols = `id::text, number, requester_id::text, owner_id::text, COALESCE(department_id::text,''), COALESCE(site_id::text,''),
 category_id::text, COALESCE(project_id::text,''), status, version, COALESCE(current_revision_id::text,''), COALESCE(approved_revision_id::text,''),
 sensitive, after_the_fact, split_flag, recurring, split_of_request_ids::text[], renewal_date, COALESCE(renews_request_id::text,''),
 COALESCE(renewal_request_id::text,''), renewal_lead_days, policy_version, needed_by, submitted_at, approved_at,
 COALESCE(after_the_fact_reason,''), COALESCE(rejection_reason,''), COALESCE(replaces_request_id::text,'')`

func scanReq(row interface{ Scan(...any) error }) (reqRow, error) {
	var r reqRow
	err := row.Scan(&r.ID, &r.Number, &r.RequesterID, &r.OwnerID, &r.DepartmentID, &r.SiteID, &r.CategoryID, &r.ProjectID, &r.Status, &r.Version,
		&r.CurrentRev, &r.ApprovedRev, &r.Sensitive, &r.AfterTheFact, &r.SplitFlag, &r.Recurring, &r.SplitOf, &r.RenewalDate, &r.RenewsID,
		&r.RenewalRequestID, &r.RenewalLeadDays, &r.PolicyVersion, &r.NeededBy, &r.SubmittedAt, &r.ApprovedAt, &r.AfterTheFactReason, &r.RejectionReason, &r.ReplacesID)
	return r, err
}

// lockRequest loads the row and holds it for the rest of the transaction.
func (a *App) lockRequest(ctx context.Context, id string) (reqRow, error) {
	if !validUUID(id) {
		return reqRow{}, NotFound("request")
	}
	r, err := scanReq(a.Q(ctx).QueryRow(ctx, `SELECT `+reqCols+` FROM requests WHERE id=$1 FOR UPDATE`, id))
	if isNoRows(err) {
		return reqRow{}, NotFound("request")
	}
	return r, err
}

func (a *App) loadRequestRow(ctx context.Context, id string) (reqRow, error) {
	if !validUUID(id) {
		return reqRow{}, NotFound("request")
	}
	r, err := scanReq(a.Q(ctx).QueryRow(ctx, `SELECT `+reqCols+` FROM requests WHERE id=$1`, id))
	if isNoRows(err) {
		return reqRow{}, NotFound("request")
	}
	return r, err
}

// actsFor says whether the person may act as the requester: they raised the request, or they own it after a handover.
func (r reqRow) actsFor(id string) bool { return id == r.RequesterID || id == r.OwnerID }

type revRow struct {
	ID, RequestID              string
	RevNo                      int
	Title, Description, Vendor string
	AmountMinor                int64
	Currency                   string
	FxRate                     string
	AmountUSD, TotalUSD        int64
	Term                       int
	PerMonth                   bool
	NoQuoteReason, QuoteID     string
	ChangeReason, CreatedBy    string
	CreatedAt                  time.Time
	Hash, Kind, Status         string
	DeltaBps                   *int32
	AckRequired                bool
	AckBy                      string
	AckAt                      *time.Time
	ApprovalFxRate             *string
	ApprovalAmountUSD          *int64
	ApprovalTotalUSD           *int64
	ApprovalFxAt               *time.Time
	FxMonth                    *string // the month whose month-end rate is locked; nil for USD and pre-v2 revisions
	ApprovalFxFallback         bool    // no month-end rate on the approval day: the submission rate is repeated
}

const revCols = `id::text, request_id::text, rev_no, title, description, vendor, amount_minor, currency, fx_rate::text, amount_usd_minor,
 total_usd_minor, term_months, amount_is_per_month, COALESCE(no_quote_reason,''), COALESCE(quote_attachment_id::text,''), change_reason,
 created_by::text, created_at, content_hash, kind, status, delta_bps, ack_required, COALESCE(ack_by::text,''), ack_at,
 approval_fx_rate::text, approval_amount_usd_minor, approval_total_usd_minor, approval_fx_at, to_char(fx_month,'YYYY-MM'), approval_fx_fallback`

func scanRev(row interface{ Scan(...any) error }) (revRow, error) {
	var r revRow
	err := row.Scan(&r.ID, &r.RequestID, &r.RevNo, &r.Title, &r.Description, &r.Vendor, &r.AmountMinor, &r.Currency, &r.FxRate, &r.AmountUSD,
		&r.TotalUSD, &r.Term, &r.PerMonth, &r.NoQuoteReason, &r.QuoteID, &r.ChangeReason, &r.CreatedBy, &r.CreatedAt, &r.Hash, &r.Kind, &r.Status,
		&r.DeltaBps, &r.AckRequired, &r.AckBy, &r.AckAt, &r.ApprovalFxRate, &r.ApprovalAmountUSD, &r.ApprovalTotalUSD, &r.ApprovalFxAt, &r.FxMonth, &r.ApprovalFxFallback)
	return r, err
}

func (a *App) loadRevision(ctx context.Context, id string) (revRow, error) {
	r, err := scanRev(a.Q(ctx).QueryRow(ctx, `SELECT `+revCols+` FROM request_revisions WHERE id=$1`, id))
	if isNoRows(err) {
		return revRow{}, NotFound("revision")
	}
	return r, err
}

func (a *App) loadRevisions(ctx context.Context, requestID string) ([]revRow, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT `+revCols+` FROM request_revisions WHERE request_id=$1 ORDER BY rev_no`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []revRow
	for rows.Next() {
		r, err := scanRev(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (r revRow) content(categoryID, projectID string) revision.Content {
	return revision.Content{Title: r.Title, Description: r.Description, Vendor: r.Vendor, AmountMinor: r.AmountMinor, Currency: r.Currency,
		PerMonth: r.PerMonth, TermMonths: r.Term, FxRate: r.FxRate, TotalUSDMinor: r.TotalUSD, NoQuoteReason: r.NoQuoteReason, QuoteID: r.QuoteID,
		CategoryID: categoryID, ProjectID: projectID}
}

func (r revRow) Money() money.Money { return money.Money{Amount: r.AmountMinor, Currency: r.Currency} }

type categoryRow struct {
	ID, Code, Name string
	IsIT           bool
	RequiresTag    string
	Active         bool
	Sort           int
}

func (c categoryRow) dto() Category {
	var rt *string
	if c.RequiresTag != "" {
		s := c.RequiresTag
		rt = &s
	}
	return Category{ID: c.ID, Code: c.Code, Name: c.Name, IsIT: c.IsIT, RequiresTag: rt, Active: c.Active, Sort: c.Sort}
}

func (c categoryRow) travel() bool { return c.RequiresTag == "trip" }

func (a *App) loadCategory(ctx context.Context, id string) (categoryRow, error) {
	if !validUUID(id) {
		return categoryRow{}, Invalid("Choose a category", FieldError{"category_id", "Choose a category"})
	}
	var c categoryRow
	err := a.Q(ctx).QueryRow(ctx, `SELECT id::text, code, name, is_it, COALESCE(requires_tag,''), active, sort FROM categories WHERE id=$1`, id).
		Scan(&c.ID, &c.Code, &c.Name, &c.IsIT, &c.RequiresTag, &c.Active, &c.Sort)
	if isNoRows(err) {
		return c, Invalid("That category does not exist", FieldError{"category_id", "That category does not exist"})
	}
	return c, err
}

type projectRow struct {
	ID, Kind, Code, Name string
	BudgetUSD            *int64
	Status               string
}

func (a *App) loadProject(ctx context.Context, id string) (projectRow, error) {
	var p projectRow
	if !validUUID(id) {
		return p, Invalid("That project does not exist", FieldError{"project_id", "That project does not exist"})
	}
	err := a.Q(ctx).QueryRow(ctx, `SELECT id::text, kind, code, name, budget_usd_minor, status FROM projects WHERE id=$1`, id).
		Scan(&p.ID, &p.Kind, &p.Code, &p.Name, &p.BudgetUSD, &p.Status)
	if isNoRows(err) {
		return p, Invalid("That project does not exist", FieldError{"project_id", "That project does not exist"})
	}
	return p, err
}

type policyRow struct {
	Version int
	Config  policy.Config
}

// currentPolicy is the highest version in effect now. Requests record the version they were routed under.
func (a *App) currentPolicy(ctx context.Context) (policyRow, error) {
	return a.policyAt(ctx, a.Clock.Now())
}

func (a *App) policyAt(ctx context.Context, at time.Time) (policyRow, error) {
	var p policyRow
	var raw []byte
	err := a.Q(ctx).QueryRow(ctx, `SELECT version, config FROM policies WHERE effective_from <= $1 ORDER BY version DESC LIMIT 1`, at).Scan(&p.Version, &raw)
	if isNoRows(err) {
		return p, Unprocessable("no_policy", "No approval policy is published yet")
	}
	if err != nil {
		return p, err
	}
	p.Config, err = decodePolicy(raw)
	return p, err
}

func (a *App) policyVersion(ctx context.Context, v int) (policyRow, error) {
	var p policyRow
	var raw []byte
	err := a.Q(ctx).QueryRow(ctx, `SELECT version, config FROM policies WHERE version=$1`, v).Scan(&p.Version, &raw)
	if err != nil {
		return p, err
	}
	p.Config, err = decodePolicy(raw)
	return p, err
}

// monthEnd is the SQL test that a rate is a month-end rate. Other rows (from before month-end rates) are history.
const monthEnd = `as_of = (date_trunc('month', as_of) + interval '1 month - 1 day')::date`

// fxRate is the latest published month-end rate on or before the day, and the month it belongs to. USD is always 1.
func (a *App) fxRate(ctx context.Context, currency string, at time.Time) (money.Rate, *time.Time, error) {
	if currency == "USD" {
		return money.MustRate("1"), nil, nil
	}
	var s string
	var asOf time.Time
	err := a.Q(ctx).QueryRow(ctx, `SELECT usd_per_unit::text, as_of FROM fx_rates WHERE currency=$1 AND as_of <= $2::date AND `+monthEnd+` ORDER BY as_of DESC LIMIT 1`, currency, at).Scan(&s, &asOf)
	if isNoRows(err) {
		last := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
		return money.Rate{}, nil, Unprocessable("no_fx_rate", fmt.Sprintf("Finance has not published the %s rate for %s", last.Format("January 2006"), currency))
	}
	if err != nil {
		return money.Rate{}, nil, err
	}
	r, err := money.ParseRate(s)
	return r, &asOf, err
}

func trimmed(s string) string { return strings.TrimSpace(s) }

func decodePolicy(raw []byte) (policy.Config, error) {
	var c policy.Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, err
	}
	return c.Normalize(), nil
}
