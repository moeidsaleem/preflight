package outbox

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

// Writer implements ports.EventWriter: it builds a CloudEvent and inserts it into the outbox in tx.
type Writer struct{ Clock clock.Clock }

func (w Writer) Write(ctx context.Context, tx pgx.Tx, typ, subject string, data any) error {
	c := w.Clock
	if c == nil {
		c = clock.Real{}
	}
	ev, err := cloudevent.New(typ, subject, data, "", c.Now())
	if err != nil {
		return err
	}
	return Insert(ctx, tx, ev)
}
