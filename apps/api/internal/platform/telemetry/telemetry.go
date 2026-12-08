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
	notificationFailures metric.Int64Counter
	eventsProcessed      metric.Int64Counter
	eventsDead           metric.Int64Counter
	consumerDuration     metric.Float64Histogram
	aiConfidence         metric.Float64Histogram
	escalations          metric.Int64Counter
}

func NewMetrics() (*Metrics, error) {
	m := otel.Meter(Scope)
	var err error
	out := &Metrics{}
	if out.requestsSubmitted, err = m.Int64Counter("preflight.requests.submitted", metric.WithDescription("Requests submitted")); err != nil {
		return nil, err
	}
	if out.timeToApprove, err = m.Float64Histogram("preflight.approval.step.duration", metric.WithUnit("s"),
		metric.WithDescription("Time from step activation to approval, per step kind"),
		metric.WithExplicitBucketBoundaries(60, 300, 900, 3600, 4*3600, 12*3600, 24*3600, 48*3600, 96*3600)); err != nil {
		return nil, err
	}
	if out.notificationsSent, err = m.Int64Counter("preflight.notifications.sent"); err != nil {
		return nil, err
	}
	if out.notificationFailures, err = m.Int64Counter("preflight.notifications.failures", metric.WithDescription("Notification send failures")); err != nil {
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
	return out, nil
}

func (m *Metrics) RequestSubmitted(ctx context.Context) {
	if m != nil {
		m.requestsSubmitted.Add(ctx, 1)
	}
}

func (m *Metrics) StepApproved(ctx context.Context, kind string, d time.Duration) {
	if m != nil && d >= 0 {
		m.timeToApprove.Record(ctx, d.Seconds(), metric.WithAttributes(attribute.String("step_kind", kind)))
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

// RecordAIConfidence is the hook the AI lane calls after each extraction.
func (m *Metrics) RecordAIConfidence(ctx context.Context, confidence float64) {
	if m != nil {
		m.aiConfidence.Record(ctx, confidence)
	}
}

// RegisterDBGauges installs observable gauges computed from Postgres at scrape time:
// pending approvals per approver, overdue approvals, outbox queue depth and lag.
// overdueAfter is the reminder SLA used to decide "overdue".
func RegisterDBGauges(pool *pgxpool.Pool, overdueAfter time.Duration) error {
	m := otel.Meter(Scope)
	pending, err := m.Int64ObservableGauge("preflight.approvals.pending", metric.WithDescription("Pending approval steps per approver"))
	if err != nil {
		return err
	}
	overdue, err := m.Int64ObservableGauge("preflight.approvals.overdue", metric.WithDescription("Pending steps older than the reminder SLA"))
	if err != nil {
		return err
	}
	depth, err := m.Int64ObservableGauge("preflight.outbox.queue_depth", metric.WithDescription("Unpublished outbox events"))
	if err != nil {
		return err
	}
	lag, err := m.Float64ObservableGauge("preflight.outbox.lag", metric.WithUnit("s"), metric.WithDescription("Age of the oldest unpublished outbox event"))
	if err != nil {
		return err
	}
	_, err = m.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		rows, err := pool.Query(ctx, `SELECT approver_id::text, count(*) FROM approval_steps WHERE status='pending' GROUP BY approver_id`)
		if err == nil {
			for rows.Next() {
				var id string
				var n int64
				if rows.Scan(&id, &n) == nil {
					o.ObserveInt64(pending, n, metric.WithAttributes(attribute.String("approver_id", id)))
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
		return nil
	}, pending, overdue, depth, lag)
	return err
}
