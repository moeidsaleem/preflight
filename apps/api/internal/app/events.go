package app

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/outbox"
)

// emit writes a domain event to the outbox in the command's transaction.
func (a *App) emit(ctx context.Context, tx pgx.Tx, typ, subject string, data any) error {
	ev, err := cloudevent.New(typ, subject, data, "", a.Clock.Now())
	if err != nil {
		return err
	}
	return outbox.Insert(ctx, tx, ev)
}
