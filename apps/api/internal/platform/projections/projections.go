// Package projections keeps the dashboard read model (spend_facts) up to date from the event stream and
// can rebuild it from the event log. Events are the change feed: each request event refreshes that request's
// fact row (CQRS-lite), inside the same transaction that records the event as processed.
package projections

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

const Consumer = "projector"

const refreshSQL = `
INSERT INTO spend_facts (request_id, status, department_id, site_id, project_id, project_kind, category_id, requester_id, sensitive, currency,
                         total_usd_minor, paid_usd_minor, submitted_at, approved_at, paid_at, month)
SELECT f.id, f.status, f.department_id, f.site_id, f.project_id, p.kind, f.category_id, f.requester_id, f.sensitive, f.currency,
       f.total_usd_minor, f.paid_usd_minor, f.submitted_at, f.approved_at, f.paid_at,
       date_trunc('month', COALESCE(f.approved_at, f.submitted_at, f.created_at))::date
FROM request_facts f LEFT JOIN projects p ON p.id = f.project_id
WHERE f.id = $1 AND f.status NOT IN ('draft','withdrawn','cancelled')
ON CONFLICT (request_id) DO UPDATE SET
  status = EXCLUDED.status, department_id = EXCLUDED.department_id, site_id = EXCLUDED.site_id, project_id = EXCLUDED.project_id,
  project_kind = EXCLUDED.project_kind, category_id = EXCLUDED.category_id, requester_id = EXCLUDED.requester_id, sensitive = EXCLUDED.sensitive,
  currency = EXCLUDED.currency, total_usd_minor = EXCLUDED.total_usd_minor, paid_usd_minor = EXCLUDED.paid_usd_minor,
  submitted_at = EXCLUDED.submitted_at, approved_at = EXCLUDED.approved_at, paid_at = EXCLUDED.paid_at, month = EXCLUDED.month`

// Refresh recomputes one request's fact row (and removes it when the request is back to draft, withdrawn, cancelled or gone).
func Refresh(ctx context.Context, tx pgx.Tx, requestID string) error {
	tag, err := tx.Exec(ctx, refreshSQL, requestID)
	if err != nil {
		return fmt.Errorf("refresh fact %s: %w", requestID, err)
	}
	if tag.RowsAffected() == 0 {
		_, err = tx.Exec(ctx, `DELETE FROM spend_facts WHERE request_id = $1`, requestID)
	}
	return err
}

// BusConsumer is the "projector" consumer.
func BusConsumer(pool *pgxpool.Pool) bus.Consumer {
	return bus.Consumer{
		Name:  Consumer,
		Types: cloudevent.RequestEventTypes,
		Handle: bus.InTx(pool, Consumer, func(ctx context.Context, tx pgx.Tx, ev cloudevent.Event) error {
			return Refresh(ctx, tx, ev.Subject)
		}),
	}
}

// Totals is the comparison the rebuild demo shows.
type Totals struct {
	Facts         int   `json:"facts"`
	TotalUSDMinor int64 `json:"total_usd_minor"`
	ApprovedUSD   int64 `json:"approved_usd_minor"`
	PaidUSDMinor  int64 `json:"paid_usd_minor"`
}

func totals(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}) (Totals, error) {
	var t Totals
	err := q.QueryRow(ctx, `SELECT count(*), COALESCE(sum(total_usd_minor),0), COALESCE(sum(total_usd_minor) FILTER (WHERE status IN ('approved','invoiced','paid','closed')),0), COALESCE(sum(paid_usd_minor),0) FROM spend_facts`).
		Scan(&t.Facts, &t.TotalUSDMinor, &t.ApprovedUSD, &t.PaidUSDMinor)
	return t, err
}

// RebuildResult reports the totals before the wipe and after the replay, and how many events were replayed.
type RebuildResult struct {
	Before   Totals `json:"before"`
	Wiped    Totals `json:"wiped"`
	After    Totals `json:"after"`
	Events   int    `json:"events_replayed"`
	Requests int    `json:"requests_rebuilt"`
	Match    bool   `json:"totals_match"`
}

// Rebuild wipes spend_facts and replays the outbox event log in sequence order. It runs in one transaction,
// so readers see the old table until the new one is complete. With wipeOnly the table is emptied and left empty
// (the demo shows an empty dashboard, then a rebuild).
func Rebuild(ctx context.Context, pool *pgxpool.Pool, wipeOnly bool) (RebuildResult, error) {
	var res RebuildResult
	tx, err := pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7002)`); err != nil {
		return res, err
	}
	if res.Before, err = totals(ctx, tx); err != nil {
		return res, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM spend_facts`); err != nil {
		return res, err
	}
	if res.Wiped, err = totals(ctx, tx); err != nil {
		return res, err
	}
	if wipeOnly {
		res.After = res.Wiped
		return res, tx.Commit(ctx)
	}
	rows, err := tx.Query(ctx, `SELECT subject, payload FROM outbox WHERE type = ANY($1) ORDER BY seq`, cloudevent.RequestEventTypes)
	if err != nil {
		return res, err
	}
	seen := map[string]bool{}
	var order []string
	for rows.Next() {
		var subject string
		var payload json.RawMessage
		if err := rows.Scan(&subject, &payload); err != nil {
			rows.Close()
			return res, err
		}
		res.Events++
		if !seen[subject] {
			seen[subject] = true
			order = append(order, subject)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	for _, id := range order {
		if err := Refresh(ctx, tx, id); err != nil {
			return res, err
		}
	}
	res.Requests = len(order)
	if res.After, err = totals(ctx, tx); err != nil {
		return res, err
	}
	res.Match = res.Before == res.After
	return res, tx.Commit(ctx)
}
