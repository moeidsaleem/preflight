package bus

import (
	"context"
	"fmt"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

// Inline is the Postgres-only bus: Publish dispatches to the registered consumers in-process, in
// order, and returns once every consumer has handled or dead-lettered the event. The outbox relay
// only marks the row published after Publish returns, so a crash re-dispatches the event and the
// idempotent consumers absorb the duplicate.
type Inline struct{ *Runner }

func NewInline(opt Options) *Inline { return &Inline{Runner: NewRunner(opt)} }

func (b *Inline) Mode() string                                      { return "postgres" }
func (b *Inline) Start(context.Context) error                       { return nil }
func (b *Inline) Ping(context.Context) error                        { return nil }
func (b *Inline) Close()                                            {}
func (b *Inline) Pending(context.Context) (map[string]int64, error) { return map[string]int64{}, nil }

func (b *Inline) Publish(ctx context.Context, ev cloudevent.Event) error {
	for _, c := range b.Consumers() {
		if !c.handles(ev.Type) {
			continue
		}
		if err := b.Execute(ctx, c, ev); err != nil {
			return err
		}
	}
	return nil
}

func (b *Inline) Deliver(ctx context.Context, consumer string, ev cloudevent.Event) error {
	c, ok := b.Consumer(consumer)
	if !ok {
		return fmt.Errorf("unknown consumer %q", consumer)
	}
	return b.executeStrict(ctx, c, ev)
}

// executeStrict is Execute for replays: a failure is returned to the caller instead of re-dead-lettered.
func (r *Runner) executeStrict(ctx context.Context, c Consumer, ev cloudevent.Event) error {
	if r.opt.Seen != nil {
		if done, err := r.opt.Seen.Seen(ctx, c.Name, ev.ID); err == nil && done {
			return nil
		}
	}
	var err error
	for attempt := 1; attempt <= 3; attempt++ {
		if err = r.once(ctx, c, ev, attempt); err == nil {
			if r.opt.Seen != nil {
				return r.opt.Seen.Mark(ctx, c.Name, ev.ID)
			}
			return nil
		}
		if attempt < 3 {
			r.opt.Sleep(ctx, r.opt.Backoff(attempt))
		}
	}
	return err
}
