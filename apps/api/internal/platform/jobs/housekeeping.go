package jobs

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

// DelegationExpiry announces the end of delegations exactly once (the audit trail and both people hear of it).
// Authority itself stops by time: core checks ends_at on every decision. This job makes the end visible.
type DelegationExpiry struct {
	Pool   *pgxpool.Pool
	Clock  clock.Clock
	Events ports.EventWriter
	Audit  ports.Auditor
}

func (d *DelegationExpiry) Run(ctx context.Context) (int, error) {
	now := time.Now().UTC()
	if d.Clock != nil {
		now = d.Clock.Now()
	}
	rows, err := d.Pool.Query(ctx, `
SELECT g.id::text, g.delegator_id::text, g.delegate_id::text, g.starts_at, g.ends_at
FROM delegations g
WHERE g.revoked_at IS NULL AND g.ends_at <= $1 AND NOT EXISTS (SELECT 1 FROM delegation_endings e WHERE e.delegation_id = g.id)
ORDER BY g.ends_at`, now)
	if err != nil {
		return 0, err
	}
	type dlg struct {
		ID, From, To string
		Start, End   time.Time
	}
	var list []dlg
	for rows.Next() {
		var x dlg
		if err := rows.Scan(&x.ID, &x.From, &x.To, &x.Start, &x.End); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, x)
	}
	rows.Close()
	n := 0
	for _, x := range list {
		tx, err := d.Pool.Begin(ctx)
		if err != nil {
			return n, err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO delegation_endings (delegation_id, ended_at) VALUES ($1,$2) ON CONFLICT DO NOTHING`, x.ID, now)
		if err != nil {
			_ = tx.Rollback(ctx)
			return n, err
		}
		if tag.RowsAffected() == 1 {
			if d.Events != nil {
				if err := d.Events.Write(ctx, tx, cloudevent.DelegationEnded, x.From, cloudevent.DelegationPayload{
					DelegationID: x.ID, DelegatorID: x.From, DelegateID: x.To, StartsAt: x.Start.Format(time.RFC3339), EndsAt: x.End.Format(time.RFC3339)}); err != nil {
					_ = tx.Rollback(ctx)
					return n, err
				}
			}
			if d.Audit != nil {
				if err := d.Audit.Append(ctx, tx, ports.AuditEntry{Summary: "Delegation ended on its end date", Action: "delegation.ended", EntityType: "delegation", EntityID: x.ID, OnBehalfOf: x.From,
					Data: map[string]any{"delegator_id": x.From, "delegate_id": x.To, "ended_by": "expiry"}}); err != nil {
					_ = tx.Rollback(ctx)
					return n, err
				}
			}
			n++
		}
		if err := tx.Commit(ctx); err != nil {
			return n, err
		}
	}
	return n, nil
}

// Cleanup removes expired confirm tokens and idempotency keys.
type Cleanup struct {
	Pool  *pgxpool.Pool
	Clock clock.Clock
}

type CleanupResult struct{ Tokens, IdempotencyKeys int64 }

func (c *Cleanup) Run(ctx context.Context) (CleanupResult, error) {
	now := time.Now().UTC()
	if c.Clock != nil {
		now = c.Clock.Now()
	}
	var out CleanupResult
	tag, err := c.Pool.Exec(ctx, `DELETE FROM action_tokens WHERE expires_at < $1::timestamptz - interval '1 day' OR (used_at IS NOT NULL AND used_at < $1::timestamptz - interval '7 days')`, now)
	if err != nil {
		return out, err
	}
	out.Tokens = tag.RowsAffected()
	tag, err = c.Pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE expires_at < $1`, now)
	if err != nil {
		return out, err
	}
	out.IdempotencyKeys = tag.RowsAffected()
	return out, nil
}
