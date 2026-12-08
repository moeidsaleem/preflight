// Package bus is the event transport. Publisher has two implementations: NATS JetStream and a
// Postgres-only in-process dispatcher. Both run consumers through the same Runner, so retry,
// idempotency, dead-lettering and tracing behave identically in either mode.
package bus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
)

type Handler func(ctx context.Context, ev cloudevent.Event) error

// Consumer is a durable, named subscriber. Name is the key in processed_events.
type Consumer struct {
	Name        string
	Types       []string
	Handle      Handler
	MaxAttempts int // 0 = Options default
}

// Publisher ships an event to subscribers. Implementations must be safe for concurrent use.
type Publisher interface {
	Publish(ctx context.Context, ev cloudevent.Event) error
	Ping(ctx context.Context) error
	Close()
}

// Bus is a Publisher that also runs consumers.
type Bus interface {
	Publisher
	Register(c Consumer)
	Start(ctx context.Context) error
	// Deliver runs one consumer on one event with the full retry path (used by dead-letter replay).
	Deliver(ctx context.Context, consumer string, ev cloudevent.Event) error
	Mode() string
	// Pending reports queued-but-unhandled events per consumer, where the transport knows.
	Pending(ctx context.Context) (map[string]int64, error)
}

// DeadLetterSink records a poisoned event.
type DeadLetterSink interface {
	Put(ctx context.Context, consumer string, ev cloudevent.Event, cause error, attempts int) error
}

// Seen is the idempotency store (processed_events).
type Seen interface {
	Seen(ctx context.Context, consumer, eventID string) (bool, error)
	Mark(ctx context.Context, consumer, eventID string) error
}

// Options tune the Runner.
type Options struct {
	MaxAttempts int                                        // default 5
	Backoff     func(attempt int) time.Duration            // default 500ms * 2^(attempt-1), capped at 15s
	Sleep       func(ctx context.Context, d time.Duration) // default real sleep; tests inject a no-op
	Logger      *slog.Logger
	Metrics     *telemetry.Metrics
	Seen        Seen
	DeadLetters DeadLetterSink
	// OnDeadLetter lets a transport add its own record (the NATS DLQ stream).
	OnDeadLetter func(ctx context.Context, consumer string, ev cloudevent.Event, cause error, attempts int)
}

func (o *Options) defaults() {
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 5
	}
	if o.Backoff == nil {
		o.Backoff = func(attempt int) time.Duration {
			d := 500 * time.Millisecond << (attempt - 1)
			if d > 15*time.Second {
				d = 15 * time.Second
			}
			return d
		}
	}
	if o.Sleep == nil {
		o.Sleep = func(ctx context.Context, d time.Duration) {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
			case <-t.C:
			}
		}
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
}

// Runner executes one consumer on one event: idempotency check, trace span joined to the originating
// request, panic recovery, bounded retries with backoff, dead-letter on exhaustion.
type Runner struct {
	opt  Options
	mu   sync.RWMutex
	cons map[string]Consumer
}

func NewRunner(opt Options) *Runner {
	opt.defaults()
	return &Runner{opt: opt, cons: map[string]Consumer{}}
}

func (r *Runner) Register(c Consumer) {
	r.mu.Lock()
	r.cons[c.Name] = c
	r.mu.Unlock()
}

func (r *Runner) Consumers() []Consumer {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Consumer, 0, len(r.cons))
	for _, c := range r.cons {
		out = append(out, c)
	}
	return out
}

func (r *Runner) Consumer(name string) (Consumer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.cons[name]
	return c, ok
}

func (c Consumer) handles(typ string) bool {
	for _, t := range c.Types {
		if t == typ {
			return true
		}
	}
	return false
}

// ErrPermanent marks an error retries cannot fix; the event is dead-lettered at once.
var ErrPermanent = errors.New("permanent failure")

// Execute runs consumer c on ev. It returns nil when the event was handled (or already handled),
// and also nil when it was dead-lettered; it returns an error only when the dead-letter write failed
// or ctx was cancelled, in which case the transport must redeliver.
func (r *Runner) Execute(ctx context.Context, c Consumer, ev cloudevent.Event) error {
	if r.opt.Seen != nil {
		done, err := r.opt.Seen.Seen(ctx, c.Name, ev.ID)
		if err != nil {
			return fmt.Errorf("idempotency check: %w", err)
		}
		if done {
			r.opt.Metrics.EventProcessed(ctx, c.Name, "duplicate", 0)
			return nil
		}
	}
	max := c.MaxAttempts
	if max <= 0 {
		max = r.opt.MaxAttempts
	}
	var last error
	for attempt := 1; attempt <= max; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		start := time.Now()
		err := r.once(ctx, c, ev, attempt)
		if err == nil {
			if r.opt.Seen != nil {
				if merr := r.opt.Seen.Mark(ctx, c.Name, ev.ID); merr != nil {
					return fmt.Errorf("mark processed: %w", merr)
				}
			}
			r.opt.Metrics.EventProcessed(ctx, c.Name, "ok", time.Since(start))
			return nil
		}
		last = err
		r.opt.Metrics.EventProcessed(ctx, c.Name, "error", time.Since(start))
		r.opt.Logger.WarnContext(ctx, "consumer failed", "consumer", c.Name, "event_id", ev.ID, "type", ev.Type, "attempt", attempt, "err", err.Error())
		if errors.Is(err, ErrPermanent) {
			max = attempt
			break
		}
		if attempt < max {
			r.opt.Sleep(ctx, r.opt.Backoff(attempt))
		}
	}
	return r.deadLetter(ctx, c, ev, last, max)
}

func (r *Runner) deadLetter(ctx context.Context, c Consumer, ev cloudevent.Event, cause error, attempts int) error {
	if r.opt.DeadLetters != nil {
		if err := r.opt.DeadLetters.Put(ctx, c.Name, ev, cause, attempts); err != nil {
			return fmt.Errorf("dead-letter write: %w", err)
		}
	}
	if r.opt.OnDeadLetter != nil {
		r.opt.OnDeadLetter(ctx, c.Name, ev, cause, attempts)
	}
	r.opt.Metrics.EventDeadLettered(ctx, c.Name)
	r.opt.Logger.ErrorContext(ctx, "event dead-lettered", "consumer", c.Name, "event_id", ev.ID, "type", ev.Type, "attempts", attempts)
	return nil
}

func (r *Runner) once(ctx context.Context, c Consumer, ev cloudevent.Event, attempt int) (err error) {
	ctx = telemetry.WithTraceparent(ctx, ev.Traceparent)
	ctx, span := telemetry.Tracer().Start(ctx, "consume "+cloudevent.TypeTail(ev.Type),
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "preflight-bus"),
			attribute.String("messaging.consumer", c.Name),
			attribute.String("messaging.message.id", ev.ID),
			attribute.String("event.type", ev.Type),
			attribute.String("event.subject", ev.Subject),
			attribute.Int("attempt", attempt),
		))
	defer func() {
		if p := recover(); p != nil {
			r.opt.Logger.ErrorContext(ctx, "consumer panic", "consumer", c.Name, "stack", string(debug.Stack()))
			err = fmt.Errorf("panic in consumer %s: %v", c.Name, p)
		}
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()
	return c.Handle(ctx, ev)
}
