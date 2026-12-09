package httpapi

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

type httpMetrics struct {
	duration metric.Float64Histogram
}

var chainOK atomic.Int64 // 1 = last verification passed, 0 = failed, -1 = not yet verified

// auditAnchor is the newest published head of the audit chain: written to the log and exposed as a gauge once a day,
// so a copy of the head exists outside the database (Loki, Prometheus) from which a later rewrite can be exposed.
type auditAnchor struct {
	Seq  int64
	Hash string
	At   time.Time
}

const anchorEvery = 24 * time.Hour

var lastAnchor atomic.Pointer[auditAnchor]

func init() { chainOK.Store(-1) }

// anchorIfDue records v as the anchor when none exists or the last one is a day old. It reports whether it did.
func (s *Server) anchorIfDue(v app.Verification, now time.Time) bool {
	if !v.OK || v.HeadSeq == 0 {
		return false
	}
	if last := lastAnchor.Load(); last != nil && now.Sub(last.At) < anchorEvery {
		return false
	}
	lastAnchor.Store(&auditAnchor{Seq: v.HeadSeq, Hash: v.HeadHash, At: now})
	s.Log.Info("audit anchor", "seq", v.HeadSeq, "head_hash", v.HeadHash, "chain_version", v.ChainVersion, "entries", v.Checked, "keyed_from_seq", v.KeyedFromSeq)
	if s.App != nil { // the same anchor goes to the file outside the database, which Verify compares the chain against
		if err := s.App.AppendAnchor(v, now); err != nil {
			s.Log.Error("audit anchor could not be written to the anchor file", "err", err)
		}
	}
	return true
}

// initMetrics registers RED instruments (semconv names, see docs/slo.md) and the audit-chain gauge.
func (s *Server) initMetrics() error {
	m := otel.Meter("preflight/api")
	h, err := m.Float64Histogram("http.server.request.duration", metric.WithUnit("s"), metric.WithDescription("HTTP server request duration"),
		metric.WithExplicitBucketBoundaries(0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.3, 0.5, 1, 2.5, 5, 10))
	if err != nil {
		return err
	}
	s.metrics = &httpMetrics{duration: h}
	_, err = m.Int64ObservableGauge("preflight.audit.chain_ok", metric.WithDescription("1 when the audit hash chain verified at the last check"),
		metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			if v := chainOK.Load(); v >= 0 {
				o.Observe(v)
			}
			return nil
		}))
	if err != nil {
		return err
	}
	_, err = m.Int64ObservableGauge("preflight.audit.anchor_seq", metric.WithDescription("Sequence number of the last published audit anchor; the head hash is the head_hash attribute"),
		metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			if a := lastAnchor.Load(); a != nil {
				o.Observe(a.Seq, metric.WithAttributes(attribute.String("head_hash", a.Hash)))
			}
			return nil
		}))
	if err != nil {
		return err
	}
	_, err = m.Int64ObservableGauge("preflight.audit.anchor_timestamp", metric.WithUnit("s"), metric.WithDescription("Unix time of the last published audit anchor"),
		metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			if a := lastAnchor.Load(); a != nil {
				o.Observe(a.At.Unix())
			}
			return nil
		}))
	return err
}

func (s *Server) recordRequest(ctx context.Context, method, route string, status int, d time.Duration) {
	if s.metrics == nil {
		return
	}
	s.metrics.duration.Record(ctx, d.Seconds(), metric.WithAttributes(
		attribute.String("http.route", route), attribute.String("http.request.method", method), attribute.Int("http.response.status_code", status)))
}

// WatchAuditChain verifies the chain now and then every interval, keeping the gauge current.
func (s *Server) WatchAuditChain(ctx context.Context, every time.Duration) {
	check := func() {
		v, err := s.App.VerifyAudit(ctx)
		switch {
		case err != nil:
			s.Log.Warn("audit chain check failed to run", "err", err)
		case v.OK:
			chainOK.Store(1)
			s.anchorIfDue(v, time.Now())
		default:
			chainOK.Store(0)
			s.Log.Error("audit chain does not verify", "first_bad_seq", v.FirstBadSeq, "message", v.Message)
		}
	}
	go func() {
		check()
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				check()
			}
		}
	}()
}
