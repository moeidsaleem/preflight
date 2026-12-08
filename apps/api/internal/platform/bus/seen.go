package bus

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

// PGSeen implements Seen on processed_events(consumer, event_id).
type PGSeen struct{ Pool *pgxpool.Pool }

func (s PGSeen) Seen(ctx context.Context, consumer, eventID string) (bool, error) {
	var one int
	err := s.Pool.QueryRow(ctx, `SELECT 1 FROM processed_events WHERE consumer=$1 AND event_id=$2`, consumer, eventID).Scan(&one)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s PGSeen) Mark(ctx context.Context, consumer, eventID string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO processed_events (consumer, event_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, consumer, eventID)
	return err
}

// InTx adapts a transactional handler: the processed_events insert and the handler's writes commit
// together, so a duplicate delivery changes nothing (effectively once even if the process dies mid-way).
func InTx(pool *pgxpool.Pool, consumer string, fn func(ctx context.Context, tx pgx.Tx, ev cloudevent.Event) error) Handler {
	return func(ctx context.Context, ev cloudevent.Event) error {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		tag, err := tx.Exec(ctx, `INSERT INTO processed_events (consumer, event_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, consumer, ev.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		if err := fn(ctx, tx, ev); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
}
