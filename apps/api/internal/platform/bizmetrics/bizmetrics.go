// Package bizmetrics turns domain events into the business metrics in docs/slo.md.
package bizmetrics

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
)

// stepLabel maps step kinds to the metric label values (manager, it, coo, finance).
func stepLabel(kind string) string {
	switch kind {
	case "line_manager", "dept_head":
		return "manager"
	case "finance_ack":
		return "finance"
	}
	return kind
}

// Consumer is the "metrics" bus consumer.
func Consumer(pool *pgxpool.Pool, m *telemetry.Metrics) bus.Consumer {
	return bus.Consumer{
		Name:  "metrics",
		Types: []string{cloudevent.RequestSubmitted, cloudevent.StepApproved, cloudevent.StepRejected},
		Handle: func(ctx context.Context, ev cloudevent.Event) error {
			switch ev.Type {
			case cloudevent.RequestSubmitted:
				var category, site string
				err := pool.QueryRow(ctx, `SELECT COALESCE(c.code,''), COALESCE(s.code,'') FROM requests r JOIN categories c ON c.id=r.category_id LEFT JOIN sites s ON s.id=r.site_id WHERE r.id=$1`, ev.Subject).Scan(&category, &site)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				m.RequestSubmitted(ctx, category, site)
			default:
				var p struct {
					StepID string `json:"step_id"`
				}
				if err := ev.Decode(&p); err != nil || p.StepID == "" {
					return nil
				}
				var kind string
				var activated, decided *time.Time
				err := pool.QueryRow(ctx, `SELECT kind, activated_at, decided_at FROM approval_steps WHERE id=$1`, p.StepID).Scan(&kind, &activated, &decided)
				if errors.Is(err, pgx.ErrNoRows) {
					return nil
				}
				if err != nil {
					return err
				}
				end := ev.Time
				if decided != nil {
					end = *decided
				}
				if activated != nil {
					m.StepDecided(ctx, stepLabel(kind), end.Sub(*activated))
				}
			}
			return nil
		},
	}
}
