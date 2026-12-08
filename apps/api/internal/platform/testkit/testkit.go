// Package testkit has small fixtures shared by platform tests: users, a request and its events.
package testkit

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/outbox"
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
