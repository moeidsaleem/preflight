// Package outbox writes domain events in the command transaction and relays them to the bus.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
)

const NotifyChannel = "preflight_outbox"

// Insert stores ev in the outbox inside the caller's transaction. When ev has no traceparent the
// one in ctx is used, so async work joins the trace of the request that caused it.
func Insert(ctx context.Context, tx pgx.Tx, ev cloudevent.Event) error {
	if ev.Traceparent == "" {
		ev.Traceparent = telemetry.Traceparent(ctx)
	}
	if ev.Source == "" {
		ev.Source = cloudevent.Source
	}
	if ev.SchemaVersion == 0 {
		ev.SchemaVersion = 1
	}
	if ev.Time.IsZero() {
		ev.Time = time.Now().UTC()
	}
	data := ev.Data
	if len(data) == 0 {
		data = json.RawMessage(`{}`)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO outbox (id, type, subject, source, schema_version, payload, traceparent, created_at)
VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,''),$8)`,
		ev.ID, ev.Type, ev.Subject, ev.Source, ev.SchemaVersion, data, ev.Traceparent, ev.Time); err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	_, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, NotifyChannel, ev.ID)
	return err
}

// Relay moves unpublished outbox rows to the Publisher in sequence order.
// Per request (subject) the order is preserved: a failing row holds back later rows of the same
// subject until its backoff elapses, while other subjects keep flowing.
type Relay struct {
	Pool    *pgxpool.Pool
	Pub     bus.Publisher
	Clock   clock.Clock
	Batch   int
	Poll    time.Duration
	Backoff func(attempts int) time.Duration
	Log     *slog.Logger
	lockKey int64
}

func (r *Relay) defaults() {
	if r.Clock == nil {
		r.Clock = clock.Real{}
	}
	if r.Batch <= 0 {
		r.Batch = 100
	}
	if r.Poll <= 0 {
		r.Poll = 500 * time.Millisecond
	}
	if r.Backoff == nil {
		r.Backoff = func(a int) time.Duration {
			d := time.Second << min(a, 6)
			if d > time.Minute {
				d = time.Minute
			}
			return d
		}
	}
	if r.Log == nil {
		r.Log = slog.Default()
	}
	r.lockKey = 0x70726566 // "pref"
}

type row struct {
	ev       cloudevent.Event
	attempts int
}

// Drain publishes everything currently publishable, in batches, and returns the count published.
func (r *Relay) Drain(ctx context.Context) (int, error) {
	r.defaults()
	total := 0
	for {
		n, err := r.drainBatch(ctx)
		total += n
		if err != nil || n < r.Batch {
			return total, err
		}
	}
}

func (r *Relay) drainBatch(ctx context.Context) (int, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var got bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, r.lockKey).Scan(&got); err != nil {
		return 0, err
	}
	if !got {
		return 0, nil // another instance is relaying
	}
	now := r.Clock.Now()
	rows, err := tx.Query(ctx, `
SELECT o.id::text, o.seq, o.type, o.subject, o.source, o.schema_version, o.payload, COALESCE(o.traceparent,''), o.created_at, o.attempts
FROM outbox o
WHERE o.published_at IS NULL
  AND (o.next_attempt_at IS NULL OR o.next_attempt_at <= $1)
  AND NOT EXISTS (SELECT 1 FROM outbox b WHERE b.subject = o.subject AND b.published_at IS NULL AND b.seq < o.seq AND b.next_attempt_at > $1)
ORDER BY o.seq LIMIT $2`, now, r.Batch)
	if err != nil {
		return 0, err
	}
	var batch []row
	for rows.Next() {
		var rw row
		var payload []byte
		if err := rows.Scan(&rw.ev.ID, &rw.ev.Seq, &rw.ev.Type, &rw.ev.Subject, &rw.ev.Source, &rw.ev.SchemaVersion, &payload, &rw.ev.Traceparent, &rw.ev.Time, &rw.attempts); err != nil {
			rows.Close()
			return 0, err
		}
		rw.ev.SpecVersion, rw.ev.DataContentType, rw.ev.Data = cloudevent.SpecVersion, "application/json", payload
		batch = append(batch, rw)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	blocked := map[string]bool{}
	published, failures := 0, 0
	for _, rw := range batch {
		if blocked[rw.ev.Subject] {
			continue
		}
		if err := r.publishOne(ctx, rw.ev); err != nil {
			blocked[rw.ev.Subject] = true
			failures++
			next := now.Add(r.Backoff(rw.attempts + 1))
			if _, uerr := tx.Exec(ctx, `UPDATE outbox SET attempts = attempts + 1, last_error = $2, next_attempt_at = $3 WHERE id = $1`, rw.ev.ID, truncate(err.Error(), 1000), next); uerr != nil {
				return published, uerr
			}
			r.Log.WarnContext(ctx, "outbox publish failed", "event_id", rw.ev.ID, "type", rw.ev.Type, "attempts", rw.attempts+1, "err", err.Error())
			if failures >= 3 { // the transport is down; stop hammering it
				break
			}
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at = $2, last_error = NULL, next_attempt_at = NULL WHERE id = $1`, rw.ev.ID, now); err != nil {
			return published, err
		}
		published++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return published, nil
}

func (r *Relay) publishOne(ctx context.Context, ev cloudevent.Event) error {
	ctx = telemetry.WithTraceparent(ctx, ev.Traceparent)
	ctx, span := telemetry.Tracer().Start(ctx, "outbox publish "+cloudevent.TypeTail(ev.Type),
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(attribute.String("event.id", ev.ID), attribute.String("event.type", ev.Type), attribute.String("event.subject", ev.Subject)))
	defer span.End()
	// The consumers should hang under this span's trace; keep the stored traceparent so they join the click's trace.
	if err := r.Pub.Publish(ctx, ev); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Run drains on a poll interval and immediately when LISTEN/NOTIFY signals a new event.
func (r *Relay) Run(ctx context.Context) {
	r.defaults()
	wake := make(chan struct{}, 1)
	go r.listen(ctx, wake)
	t := time.NewTicker(r.Poll)
	defer t.Stop()
	for {
		if _, err := r.Drain(ctx); err != nil && ctx.Err() == nil {
			r.Log.ErrorContext(ctx, "outbox drain failed", "err", err.Error())
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-wake:
		}
	}
}

func (r *Relay) listen(ctx context.Context, wake chan<- struct{}) {
	for ctx.Err() == nil {
		conn, err := r.Pool.Acquire(ctx)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if _, err := conn.Exec(ctx, "LISTEN "+NotifyChannel); err == nil {
			for {
				if _, err := conn.Conn().WaitForNotification(ctx); err != nil {
					break
				}
				select {
				case wake <- struct{}{}:
				default:
				}
			}
		}
		conn.Release()
		if ctx.Err() == nil {
			time.Sleep(time.Second)
		}
	}
}

// Health reports queue depth and age of the oldest unpublished event.
func Health(ctx context.Context, pool *pgxpool.Pool) (depth int64, oldestSeconds float64, err error) {
	err = pool.QueryRow(ctx, `SELECT count(*), COALESCE(EXTRACT(EPOCH FROM now()-min(created_at)),0) FROM outbox WHERE published_at IS NULL`).Scan(&depth, &oldestSeconds)
	return
}
