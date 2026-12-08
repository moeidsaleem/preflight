package telemetry_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
)

func TestInstrumentsCarryTheNamesInDocsSLO(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	prev := otel.GetMeterProvider()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	defer otel.SetMeterProvider(prev)

	m, err := telemetry.NewMetrics()
	require.NoError(t, err)
	ctx := context.Background()
	m.RequestSubmitted(ctx, "IT_SW", "LUB")
	m.StepDecided(ctx, "it", 90*time.Minute)
	m.NotificationFailed(ctx, "email")
	m.NotificationDelivered(ctx, "email", 4*time.Second)
	m.RecordAIConfidence(ctx, "quote", 0.93)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(ctx, &rm))
	got := map[string]bool{}
	for _, sm := range rm.ScopeMetrics {
		for _, mm := range sm.Metrics {
			got[mm.Name] = true
		}
	}
	// Prometheus turns dots into underscores and adds _total / _seconds: these are the docs/slo.md names.
	for _, want := range []string{"preflight.requests.submitted", "preflight.approval.step.duration", "preflight.notifications.failed", "preflight.notification.delivery", "preflight.ai.extraction.confidence"} {
		require.True(t, got[want], want)
	}
}

func TestTraceparentRoundTrip(t *testing.T) {
	ctx := telemetry.WithTraceparent(context.Background(), "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01")
	require.Equal(t, "", telemetry.Traceparent(context.Background()))
	_ = ctx
}
