// Package testkit has small fixtures shared by platform tests: users, a request and its events.
package testkit

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/outbox"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

func Must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Event builds a request event with a fresh UUIDv7.
func Event(t testing.TB, typ, subject string, data any) cloudevent.Event {
	t.Helper()
	ev, err := cloudevent.New(typ, subject, data, "", time.Now())
	Must(t, err)
	return ev
}

// Publish writes ev to the outbox in its own transaction.
func Publish(t testing.TB, pool *pgxpool.Pool, ev cloudevent.Event) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	Must(t, err)
	Must(t, outbox.Insert(ctx, tx, ev))
	Must(t, tx.Commit(ctx))
}

// InTx runs fn in a transaction and commits.
func InTx(t testing.TB, pool *pgxpool.Pool, fn func(tx pgx.Tx)) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	Must(t, err)
	fn(tx)
	Must(t, tx.Commit(ctx))
}

func Exec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	_, err := pool.Exec(context.Background(), sql, args...)
	Must(t, err)
}

func ID() string { return uuid.NewString() }

func JSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// RecAudit records audit entries instead of chaining them (the chain is the core lane's).
type RecAudit struct {
	mu      sync.Mutex
	Entries []ports.AuditEntry
}

func (r *RecAudit) Append(_ context.Context, _ pgx.Tx, e ports.AuditEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Entries = append(r.Entries, e)
	return nil
}

func (r *RecAudit) Actions() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []string{}
	for _, e := range r.Entries {
		out = append(out, e.Action)
	}
	return out
}

// OutboxTypes lists the unpublished-or-published outbox event types in order.
func OutboxTypes(t testing.TB, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT type FROM outbox ORDER BY seq`)
	Must(t, err)
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		Must(t, rows.Scan(&s))
		out = append(out, s)
	}
	return out
}

// OutboxPayloads returns payloads of the given type, in order.
func OutboxPayloads(t testing.TB, pool *pgxpool.Pool, typ string) []map[string]any {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT payload FROM outbox WHERE type=$1 ORDER BY seq`, typ)
	Must(t, err)
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var b []byte
		Must(t, rows.Scan(&b))
		m := map[string]any{}
		Must(t, json.Unmarshal(b, &m))
		out = append(out, m)
	}
	return out
}
