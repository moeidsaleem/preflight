// Package deadletter stores events a consumer could not process and lets an admin inspect and replay them.
package deadletter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

var ErrNotFound = errors.New("dead letter not found")

type Record struct {
	ID          string          `json:"id"`
	Consumer    string          `json:"consumer"`
	EventID     string          `json:"event_id"`
	EventType   string          `json:"event_type"`
	Error       string          `json:"error"`
	Attempts    int             `json:"attempts"`
	CreatedAt   time.Time       `json:"created_at"`
	ReplayedAt  *time.Time      `json:"replayed_at"`
	ReplayError *string         `json:"last_replay_error,omitempty"`
	Event       json.RawMessage `json:"event,omitempty"`
	Redacted    bool            `json:"redacted,omitempty"` // the event concerns a request the viewer cannot see
}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Put records a dead letter. A second dead-lettering of the same (consumer, event) while one is open updates it.
func (s *Store) Put(ctx context.Context, consumer string, ev cloudevent.Event, cause error, attempts int) error {
	full, err := ev.Marshal()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
INSERT INTO dead_letters (consumer, event_id, event_type, payload, event, error, attempts)
VALUES ($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT (consumer, event_id) WHERE replayed_at IS NULL
DO UPDATE SET error = EXCLUDED.error, attempts = dead_letters.attempts + EXCLUDED.attempts`,
		consumer, ev.ID, ev.Type, nonEmpty(ev.Data), full, truncate(cause.Error(), 2000), attempts)
	return err
}

func nonEmpty(b json.RawMessage) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage(`{}`)
	}
	return b
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

const selectCols = `id::text, consumer, event_id::text, event_type, error, attempts, created_at, replayed_at, last_replay_error, COALESCE(event, '{}'::jsonb)`

func scan(row pgx.Row) (Record, error) {
	var r Record
	var ev []byte
	err := row.Scan(&r.ID, &r.Consumer, &r.EventID, &r.EventType, &r.Error, &r.Attempts, &r.CreatedAt, &r.ReplayedAt, &r.ReplayError, &ev)
	r.Event = ev
	return r, err
}

func (s *Store) List(ctx context.Context, includeReplayed bool, limit int) ([]Record, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `SELECT ` + selectCols + ` FROM dead_letters`
	if !includeReplayed {
		q += ` WHERE replayed_at IS NULL`
	}
	q += ` ORDER BY created_at DESC LIMIT $1`
	rows, err := s.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		r, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, id string) (Record, error) {
	r, err := scan(s.pool.QueryRow(ctx, `SELECT `+selectCols+` FROM dead_letters WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	return r, err
}

func (s *Store) MarkReplayed(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE dead_letters SET replayed_at = now(), replay_attempts = replay_attempts + 1, last_replay_error = NULL WHERE id = $1`, id)
	return err
}

func (s *Store) MarkReplayFailed(ctx context.Context, id string, cause error) error {
	_, err := s.pool.Exec(ctx, `UPDATE dead_letters SET replay_attempts = replay_attempts + 1, last_replay_error = $2 WHERE id = $1`, id, truncate(cause.Error(), 2000))
	return err
}

func (s *Store) CountOpen(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM dead_letters WHERE replayed_at IS NULL`).Scan(&n)
	return n, err
}

// Deliverer re-runs one consumer on one event (implemented by the bus).
type Deliverer interface {
	Deliver(ctx context.Context, consumer string, ev cloudevent.Event) error
}

// Service replays dead letters through the bus.
type Service struct {
	Store *Store
	Bus   Deliverer
	// Audit and Auth let the admin routes write an audit row for a replay; both nil means replays are not audited (unit tests).
	Audit ports.Auditor
	Auth  ports.Auth
	// Vis decides whether the viewer may see the request an event is about; the admin list and detail blank what they may not.
	Vis Visibility
}

// Visibility is the request visibility rule (platform/visibility.Checker).
type Visibility interface {
	CanSee(ctx context.Context, userID, requestID string) (bool, error)
}

// Replay re-delivers the stored event to the consumer that failed. On success the record is closed;
// on failure it stays open with the replay error recorded.
func (s *Service) Replay(ctx context.Context, id string) error {
	rec, err := s.Store.Get(ctx, id)
	if err != nil {
		return err
	}
	if rec.ReplayedAt != nil {
		return fmt.Errorf("dead letter %s already replayed", id)
	}
	ev, err := cloudevent.Unmarshal(rec.Event)
	if err != nil {
		_ = s.Store.MarkReplayFailed(ctx, id, err)
		return fmt.Errorf("stored event unreadable: %w", err)
	}
	if err := s.Bus.Deliver(ctx, rec.Consumer, ev); err != nil {
		_ = s.Store.MarkReplayFailed(ctx, id, err)
		return err
	}
	return s.Store.MarkReplayed(ctx, id)
}
