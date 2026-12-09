// Package telemetry holds the platform's OpenTelemetry instruments and trace-context helpers.
// Providers (OTLP exporters) are installed once by the process (see Setup); everything here uses the
// global providers, so tests can swap in in-memory ones.
package telemetry

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const Scope = "preflight/platform"

var tc = propagation.TraceContext{}

// Tracer returns the platform tracer.
func Tracer() trace.Tracer { return otel.Tracer(Scope) }

// Traceparent returns the W3C traceparent of the span in ctx ("" when none).
func Traceparent(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	tc.Inject(ctx, carrier)
	return carrier.Get("traceparent")
}

// WithTraceparent makes tp the remote parent in ctx so new spans join the originating request trace.
func WithTraceparent(ctx context.Context, tp string) context.Context {
	if tp == "" {
		return ctx
	}
	return tc.Extract(ctx, propagation.MapCarrier{"traceparent": tp})
}

// Metrics is the set of business and pipeline instruments. All methods are nil-safe.
type Metrics struct {
	requestsSubmitted    metric.Int64Counter
	timeToApprove        metric.Float64Histogram
	notificationsSent    metric.Int64Counter
	deliverySeconds      metric.Float64Histogram
	notificationFailures metric.Int64Counter
	eventsProcessed      metric.Int64Counter
	eventsDead           metric.Int64Counter
	consumerDuration     metric.Float64Histogram
	aiConfidence         metric.Float64Histogram
	escalations          metric.Int64Counter
	aiReads              metric.Int64Counter
	aiCapHits            metric.Int64Counter
}

func NewMetrics() (*Metrics, error) {
	m := otel.Meter(Scope)
	var err error
	out := &Metrics{}
	if out.requestsSubmitted, err = m.Int64Counter("preflight.requests.submitted", metric.WithDescription("Requests submitted")); err != nil {
		return nil, err
	}
	if out.timeToApprove, err = m.Float64Histogram("preflight.approval.step.duration", metric.WithUnit("s"),
		metric.WithDescription("Time from step activation to decision, per step"),
		metric.WithExplicitBucketBoundaries(60, 300, 900, 3600, 4*3600, 12*3600, 24*3600, 48*3600, 96*3600)); err != nil {
		return nil, err
	}
	if out.notificationsSent, err = m.Int64Counter("preflight.notifications.sent"); err != nil {
		return nil, err
	}
	if out.deliverySeconds, err = m.Float64Histogram("preflight.notification.delivery", metric.WithUnit("s"), metric.WithDescription("Event time to delivered"),
		metric.WithExplicitBucketBoundaries(1, 5, 15, 30, 60, 120, 300, 900, 3600)); err != nil {
		return nil, err
	}
	if out.notificationFailures, err = m.Int64Counter("preflight.notifications.failed", metric.WithDescription("Failed notification deliveries")); err != nil {
		return nil, err
	}
	if out.eventsProcessed, err = m.Int64Counter("preflight.events.processed"); err != nil {
		return nil, err
	}
	if out.eventsDead, err = m.Int64Counter("preflight.events.dead_lettered"); err != nil {
		return nil, err
	}
	if out.consumerDuration, err = m.Float64Histogram("preflight.consumer.duration", metric.WithUnit("s")); err != nil {
		return nil, err
	}
	if out.aiConfidence, err = m.Float64Histogram("preflight.ai.extraction.confidence", metric.WithDescription("AI extraction confidence 0..1"),
		metric.WithExplicitBucketBoundaries(0.5, 0.6, 0.7, 0.8, 0.9, 0.95, 0.99)); err != nil {
		return nil, err
	}
	if out.escalations, err = m.Int64Counter("preflight.approvals.escalations"); err != nil {
		return nil, err
	}
	if out.aiReads, err = m.Int64Counter("preflight.ai.reads", metric.WithDescription("AI reads of quotes and invoices that counted against the daily caps (the provider was called)")); err != nil {
		return nil, err
	}
	if out.aiCapHits, err = m.Int64Counter("preflight.ai.cap_hits", metric.WithDescription("AI reads refused because a daily cap was reached; scope is user or global")); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *Metrics) RequestSubmitted(ctx context.Context, category, site string) {
	if m != nil {
		m.requestsSubmitted.Add(ctx, 1, metric.WithAttributes(attribute.String("category", category), attribute.String("site", site)))
	}
}

// StepDecided records activation-to-decision time; step is manager, it, coo or finance.
func (m *Metrics) StepDecided(ctx context.Context, step string, d time.Duration) {
	if m != nil && d >= 0 {
		m.timeToApprove.Record(ctx, d.Seconds(), metric.WithAttributes(attribute.String("step", step)))
	}
}

// NotificationDelivered records event-to-delivery latency.
func (m *Metrics) NotificationDelivered(ctx context.Context, channel string, d time.Duration) {
	if m != nil && d >= 0 {
		m.deliverySeconds.Record(ctx, d.Seconds(), metric.WithAttributes(attribute.String("channel", channel)))
	}
}

func (m *Metrics) NotificationSent(ctx context.Context, channel string) {
	if m != nil {
		m.notificationsSent.Add(ctx, 1, metric.WithAttributes(attribute.String("channel", channel)))
	}
}

func (m *Metrics) NotificationFailed(ctx context.Context, channel string) {
	if m != nil {
		m.notificationFailures.Add(ctx, 1, metric.WithAttributes(attribute.String("channel", channel)))
	}
}

func (m *Metrics) EventProcessed(ctx context.Context, consumer, outcome string, d time.Duration) {
	if m == nil {
		return
	}
	a := metric.WithAttributes(attribute.String("consumer", consumer), attribute.String("outcome", outcome))
	m.eventsProcessed.Add(ctx, 1, a)
	m.consumerDuration.Record(ctx, d.Seconds(), metric.WithAttributes(attribute.String("consumer", consumer)))
}

func (m *Metrics) EventDeadLettered(ctx context.Context, consumer string) {
	if m != nil {
		m.eventsDead.Add(ctx, 1, metric.WithAttributes(attribute.String("consumer", consumer)))
	}
}

func (m *Metrics) Escalated(ctx context.Context, stage string) {
	if m != nil {
		m.escalations.Add(ctx, 1, metric.WithAttributes(attribute.String("stage", stage)))
	}
}

// RecordAIConfidence is the hook the AI lane calls after each extraction; kind is quote or invoice.
func (m *Metrics) RecordAIConfidence(ctx context.Context, kind string, confidence float64) {
	if m != nil {
		m.aiConfidence.Record(ctx, confidence, metric.WithAttributes(attribute.String("kind", kind)))
	}
}

// RegisterDBGauges installs observable gauges computed from Postgres at collection time (names per docs/slo.md):
// pending approvals per approver, overdue approvals (past the escalation SLA), outbox depth and lag,
// River queue depth per state, open dead letters.
func RegisterDBGauges(pool *pgxpool.Pool, overdueAfter time.Duration) error {
	m := otel.Meter(Scope)
	pending, err := m.Int64ObservableGauge("preflight.approvals.pending", metric.WithDescription("Open approval steps per approver"))
	if err != nil {
		return err
	}
	overdue, err := m.Int64ObservableGauge("preflight.approvals.overdue", metric.WithDescription("Steps past the escalation SLA"))
	if err != nil {
		return err
	}
	depth, err := m.Int64ObservableGauge("preflight.outbox.queue.depth", metric.WithDescription("Unpublished outbox rows"))
	if err != nil {
		return err
	}
	lag, err := m.Float64ObservableGauge("preflight.outbox.lag", metric.WithUnit("s"), metric.WithDescription("Age of the oldest unpublished outbox row"))
	if err != nil {
		return err
	}
	jobs, err := m.Int64ObservableGauge("preflight.jobs.queue.depth", metric.WithDescription("River jobs per state"))
	if err != nil {
		return err
	}
	dead, err := m.Int64ObservableGauge("preflight.dead_letters", metric.WithDescription("Open dead letters"))
	if err != nil {
		return err
	}
	_, err = m.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if rows, err := pool.Query(ctx, `SELECT approver_id::text, count(*) FROM approval_steps WHERE status='pending' GROUP BY approver_id`); err == nil {
			for rows.Next() {
				var id string
				var n int64
				if rows.Scan(&id, &n) == nil {
					o.ObserveInt64(pending, n, metric.WithAttributes(attribute.String("approver", id)))
				}
			}
			rows.Close()
		}
		var od int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM approval_steps WHERE status='pending' AND activated_at < now() - make_interval(secs => $1)`, overdueAfter.Seconds()).Scan(&od); err == nil {
			o.ObserveInt64(overdue, od)
		}
		var d int64
		var l float64
		if err := pool.QueryRow(ctx, `SELECT count(*), COALESCE(EXTRACT(EPOCH FROM now()-min(created_at)),0) FROM outbox WHERE published_at IS NULL`).Scan(&d, &l); err == nil {
			o.ObserveInt64(depth, d)
			o.ObserveFloat64(lag, l)
		}
		var dl int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM dead_letters WHERE replayed_at IS NULL`).Scan(&dl); err == nil {
			o.ObserveInt64(dead, dl)
		}
		if rows, err := pool.Query(ctx, `SELECT state::text, count(*) FROM river_job GROUP BY state`); err == nil {
			for rows.Next() {
				var st string
				var n int64
				if rows.Scan(&st, &n) == nil {
					o.ObserveInt64(jobs, n, metric.WithAttributes(attribute.String("state", st)))
				}
			}
			rows.Close()
		}
		return nil
	}, pending, overdue, depth, lag, jobs, dead)
	return err
}

// AIRead counts one read that used up a slot of the daily caps.
func (m *Metrics) AIRead(ctx context.Context) {
	if m != nil {
		m.aiReads.Add(ctx, 1)
	}
}

// AICapHit counts one refused read; scope is "user" or "global".
func (m *Metrics) AICapHit(ctx context.Context, scope string) {
	if m != nil {
		m.aiCapHits.Add(ctx, 1, metric.WithAttributes(attribute.String("scope", scope)))
	}
}
