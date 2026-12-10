package notify

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
)

type UserInfo struct {
	ID, Name, Email, Title, ManagerID string
	Roles                             []string
	Active                            bool
}

type ReqInfo struct {
	ID, Number, Title, Vendor, Currency, RequesterID, RequesterName, Category, Project, Status string
	AmountMinor, TotalUSDMinor                                                                 int64
	TermMonths                                                                                 int
	Sensitive                                                                                  bool
}

func (r ReqInfo) Amount() string {
	return money.Format(money.Money{Amount: r.AmountMinor, Currency: r.Currency})
}
func (r ReqInfo) TotalUSD() string {
	return money.Format(money.Money{Amount: r.TotalUSDMinor, Currency: "USD"})
}

// Sentence is the one line a person can decide from.
func (r ReqInfo) Sentence() string {
	s := fmt.Sprintf("%s asks for %s for %s", r.RequesterName, r.Amount(), r.Title)
	if r.TermMonths > 1 {
		s += fmt.Sprintf(", over %d months (total %s)", r.TermMonths, r.TotalUSD())
	}
	if r.Project != "" {
		s += ", " + r.Project
	}
	return s + "."
}

type lookup struct{ pool *pgxpool.Pool }

var errNoRow = errors.New("not found")

func (l lookup) user(ctx context.Context, id string) (UserInfo, error) {
	var u UserInfo
	var mgr *string
	err := l.pool.QueryRow(ctx, `SELECT id::text, display_name, email, title, manager_id::text, roles, active FROM users WHERE id = $1`, id).
		Scan(&u.ID, &u.Name, &u.Email, &u.Title, &mgr, &u.Roles, &u.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, fmt.Errorf("user %s: %w", id, errNoRow)
	}
	if mgr != nil {
		u.ManagerID = *mgr
	}
	return u, err
}

func (l lookup) usersWithRole(ctx context.Context, role string) ([]string, error) {
	rows, err := l.pool.Query(ctx, `SELECT id::text FROM users WHERE active AND $1 = ANY(roles) ORDER BY display_name`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (l lookup) activeDelegates(ctx context.Context, delegatorID string, at time.Time) ([]string, error) {
	rows, err := l.pool.Query(ctx, `SELECT delegate_id::text FROM delegations WHERE delegator_id = $1 AND revoked_at IS NULL AND $2 BETWEEN starts_at AND ends_at`, delegatorID, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// coverFor is who else is asked while the approver is away: their delegate, or, above the cover limit on a COO step,
// the Head of Finance.
func (l lookup) coverFor(ctx context.Context, approverID, requestID string, at time.Time) ([]string, error) {
	cover, err := l.activeDelegates(ctx, approverID, at)
	if err != nil || len(cover) == 0 {
		return cover, err
	}
	var over, coo bool
	if err := l.pool.QueryRow(ctx, `
SELECT COALESCE(v.total_usd_minor > (SELECT (config->>'delegate_cap_usd_minor')::bigint FROM policies ORDER BY version DESC LIMIT 1), false),
       'coo' = ANY(u.roles)
FROM requests r JOIN request_revisions v ON v.id = r.current_revision_id, users u WHERE r.id = $1 AND u.id = $2`, requestID, approverID).Scan(&over, &coo); err != nil {
		return nil, err
	}
	if !over {
		return cover, nil
	}
	if !coo {
		return nil, nil
	}
	var hof string
	if err := l.pool.QueryRow(ctx, `SELECT id::text FROM users WHERE active AND 'finance' = ANY(roles) AND 'dept_head' = ANY(roles) ORDER BY email LIMIT 1`).Scan(&hof); err != nil {
		return nil, nil
	}
	return []string{hof}, nil
}

func (l lookup) request(ctx context.Context, id string) (ReqInfo, error) {
	var r ReqInfo
	err := l.pool.QueryRow(ctx, `
SELECT r.id::text, r.number, v.title, v.vendor, v.currency::text, r.requester_id::text, u.display_name,
       c.name, COALESCE(p.name,''), r.status, v.amount_minor, v.total_usd_minor, v.term_months, r.sensitive
FROM requests r
JOIN request_revisions v ON v.id = r.current_revision_id
JOIN users u ON u.id = r.requester_id
JOIN categories c ON c.id = r.category_id
LEFT JOIN projects p ON p.id = r.project_id
WHERE r.id = $1`, id).
		Scan(&r.ID, &r.Number, &r.Title, &r.Vendor, &r.Currency, &r.RequesterID, &r.RequesterName, &r.Category, &r.Project, &r.Status, &r.AmountMinor, &r.TotalUSDMinor, &r.TermMonths, &r.Sensitive)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, fmt.Errorf("request %s: %w", id, errNoRow)
	}
	return r, err
}

// stepPosition returns "Step 2 of 3 · IT" style context for a step.
func (l lookup) stepPosition(ctx context.Context, stepID string) (seq, total int, kind string, err error) {
	err = l.pool.QueryRow(ctx, `
SELECT s.seq, (SELECT count(*) FROM approval_steps t WHERE t.request_id = s.request_id AND t.revision_id = s.revision_id AND t.status <> 'superseded'), s.kind
FROM approval_steps s WHERE s.id = $1`, stepID).Scan(&seq, &total, &kind)
	return
}

var stepLabels = map[string]string{
	"line_manager": "Line manager", "dept_head": "Department head", "it": "IT", "coo": "COO", "finance_ack": "Finance acknowledgement",
}

func stepLabel(kind string) string {
	if s, ok := stepLabels[kind]; ok {
		return s
	}
	return kind
}
