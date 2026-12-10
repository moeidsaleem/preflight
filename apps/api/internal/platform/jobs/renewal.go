package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

// Renewer creates a draft renewal request for recurring spend ahead of its renewal date. The original
// approval covered the full term value once; the renewal is a new request for the next term that the
// owner reviews and submits. One renewal per source request, ever (renews_request_id is the guard).
type Renewer struct {
	Pool     *pgxpool.Pool
	Clock    clock.Clock
	Events   ports.EventWriter
	Audit    ports.Auditor
	LeadDays int // when > 0 overrides every request's renewal_lead_days (demo trigger); otherwise each request's own value (default 30)
	Hash     func(title, vendor string, amountMinor int64, currency string, termMonths int) string
	Log      *slog.Logger
}

func defaultHash(title, vendor string, amountMinor int64, currency string, termMonths int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x1f%s\x1f%d\x1f%s\x1f%d", title, vendor, amountMinor, currency, termMonths)))
	return hex.EncodeToString(sum[:])
}

func (r *Renewer) now() time.Time {
	if r.Clock == nil {
		return time.Now().UTC()
	}
	return r.Clock.Now()
}

type dueRenewal struct {
	ID, OwnerID, RequesterID, DepartmentID, SiteID, CategoryID, ProjectID string
	Number, Title, Vendor, Currency                                       string
	AmountMinor, TotalUSDMinor, AmountUSDMinor                            int64
	TermMonths                                                            int
	FX                                                                    string
	RenewalDate                                                           time.Time
	PolicyVersion                                                         *int
	PerMonth, Sensitive                                                   bool
}

// RunWithin creates every renewal whose date is within days of today, whatever each request's own lead time
// (the demo trigger behind POST /admin/jobs/renewals/run).
func (r *Renewer) RunWithin(ctx context.Context, days int) ([]string, error) {
	cp := *r
	cp.LeadDays = days
	return cp.Run(ctx)
}

// Run creates the renewals due on the clock's date and returns the new request ids.
func (r *Renewer) Run(ctx context.Context) ([]string, error) {
	var lead any
	if r.LeadDays > 0 {
		lead = r.LeadDays
	}
	today := r.now().Truncate(24 * time.Hour)
	rows, err := r.Pool.Query(ctx, `
SELECT r.id::text, r.owner_id::text, r.requester_id::text, COALESCE(r.department_id::text,''), COALESCE(r.site_id::text,''), r.category_id::text, COALESCE(r.project_id::text,''),
       r.number, v.title, v.vendor, v.currency::text, v.amount_minor, v.total_usd_minor, v.amount_usd_minor, v.term_months, v.fx_rate::text, r.renewal_date, r.policy_version, v.amount_is_per_month, r.sensitive
FROM requests r JOIN request_revisions v ON v.id = COALESCE(r.approved_revision_id, r.current_revision_id)
WHERE r.recurring AND r.renewal_date IS NOT NULL
  AND r.status IN ('approved','invoiced','paid','closed')
  AND r.renewal_date - COALESCE($1::int, r.renewal_lead_days) <= $2::date
  AND NOT EXISTS (SELECT 1 FROM requests x WHERE x.renews_request_id = r.id)
ORDER BY r.renewal_date`, lead, today)
	if err != nil {
		return nil, err
	}
	var due []dueRenewal
	for rows.Next() {
		var d dueRenewal
		if err := rows.Scan(&d.ID, &d.OwnerID, &d.RequesterID, &d.DepartmentID, &d.SiteID, &d.CategoryID, &d.ProjectID, &d.Number, &d.Title, &d.Vendor, &d.Currency,
			&d.AmountMinor, &d.TotalUSDMinor, &d.AmountUSDMinor, &d.TermMonths, &d.FX, &d.RenewalDate, &d.PolicyVersion, &d.PerMonth, &d.Sensitive); err != nil {
			rows.Close()
			return nil, err
		}
		due = append(due, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var created []string
	for _, d := range due {
		id, err := r.create(ctx, d)
		if err != nil {
			return created, fmt.Errorf("renewal of %s: %w", d.Number, err)
		}
		if id != "" {
			created = append(created, id)
		}
	}
	return created, nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (r *Renewer) create(ctx context.Context, d dueRenewal) (string, error) {
	hash := r.Hash
	if hash == nil {
		hash = defaultHash
	}
	// A subscription is approved a year at a time, on the annual total.
	switch {
	case d.PerMonth:
		d.TotalUSDMinor = d.AmountUSDMinor * 12
	case d.TermMonths > 12:
		d.AmountMinor = d.AmountMinor * 12 / int64(d.TermMonths)
		d.AmountUSDMinor = d.AmountUSDMinor * 12 / int64(d.TermMonths)
		d.TotalUSDMinor = d.AmountUSDMinor
	}
	d.TermMonths = 12
	next := d.RenewalDate.AddDate(1, 0, 0)
	title := d.Title
	if len(title) < 9 || title[:9] != "Renewal: " {
		title = "Renewal: " + title
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var newID string
	// Guard against a concurrent run: the unique-ish check is repeated inside the transaction under a row lock.
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM requests WHERE renews_request_id = $1)`, d.ID).Scan(&exists); err != nil {
		return "", err
	}
	if exists {
		return "", nil
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "renewal:"+d.ID); err != nil {
		return "", err
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM requests WHERE renews_request_id = $1)`, d.ID).Scan(&exists); err != nil {
		return "", err
	}
	if exists {
		return "", nil
	}
	if err := tx.QueryRow(ctx, `
INSERT INTO requests (requester_id, owner_id, department_id, site_id, category_id, project_id, status, recurring, renewal_date, renews_request_id, policy_version, sensitive)
VALUES ($1,$2,$3,$4,$5,$6,'draft',true,$7,$8,NULL,$9) RETURNING id::text`,
		d.RequesterID, d.OwnerID, nilIfEmpty(d.DepartmentID), nilIfEmpty(d.SiteID), d.CategoryID, nilIfEmpty(d.ProjectID), next, d.ID, d.Sensitive).Scan(&newID); err != nil {
		return "", err
	}
	var revID string
	if err := tx.QueryRow(ctx, `
INSERT INTO request_revisions (request_id, rev_no, title, description, vendor, amount_minor, currency, fx_rate, amount_usd_minor, term_months, total_usd_minor, no_quote_reason, change_reason, created_by, content_hash, amount_is_per_month)
VALUES ($1,1,$2,$3,$4,$5,$6,$7::numeric,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id::text`,
		newID, title, "Renewal of "+d.Number+". Check the amount against the supplier's renewal quote before submitting.", d.Vendor, d.AmountMinor, d.Currency, d.FX,
		d.AmountUSDMinor, d.TermMonths, d.TotalUSDMinor, "Renewal of "+d.Number+": quote to follow", "Created automatically before the renewal date", d.OwnerID,
		hash(title, d.Vendor, d.AmountMinor, d.Currency, d.TermMonths), d.PerMonth).Scan(&revID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE requests SET current_revision_id = $1 WHERE id = $2`, revID, newID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE requests SET renewal_request_id = $1 WHERE id = $2`, newID, d.ID); err != nil {
		return "", err
	}
	if r.Events != nil {
		if err := r.Events.Write(ctx, tx, cloudevent.RenewalRequestMade, newID, map[string]any{
			"request_id": newID, "revision_id": revID, "renews_request_id": d.ID, "renewal_date": d.RenewalDate.Format("2006-01-02"), "total_usd_minor": d.TotalUSDMinor,
		}); err != nil {
			return "", err
		}
	}
	if r.Audit != nil {
		if err := r.Audit.Append(ctx, tx, ports.AuditEntry{Summary: "Renewal request drafted ahead of the renewal date of " + d.Number, Action: "request.renewal_created", EntityType: "request", EntityID: newID, RequestID: newID,
			Data: map[string]any{"renews_request_id": d.ID, "renews_number": d.Number, "renewal_date": d.RenewalDate.Format("2006-01-02")}}); err != nil {
			return "", err
		}
	}
	return newID, tx.Commit(ctx)
}
