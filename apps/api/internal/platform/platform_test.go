package platform_test

import (
	"context"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/notify"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/outbox"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
)

func TestMain(m *testing.M) {
	c := m.Run()
	dbtest.Terminate()
	os.Exit(c)
}

type mailbox struct {
	mu   sync.Mutex
	sent []notify.Mail
}

func (m *mailbox) Send(_ context.Context, x notify.Mail) error {
	m.mu.Lock()
	m.sent = append(m.sent, x)
	m.mu.Unlock()
	return nil
}
func (m *mailbox) count() int { m.mu.Lock(); defer m.mu.Unlock(); return len(m.sent) }

func run(t *testing.T, natsURL string) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	defer func() { otel.SetTracerProvider(prevTP); otel.SetTextMapPropagator(prevProp) }()

	app := fiber.New()
	box := &mailbox{}
	p, err := platform.Start(context.Background(), platform.Deps{
		Pool: pool, API: app.Group("/api/v1"), Root: app, Mailer: box,
		Auth:   func(c fiber.Ctx) (ports.Actor, bool) { u := c.Get("X-User"); return ports.Actor{ID: u}, u != "" },
		Admin:  func(c fiber.Ctx) error { return c.Next() },
		Config: platform.Config{NatsURL: natsURL, PublicURL: "https://preflight.example", SCIMToken: "tok", DemoMode: true},
	})
	require.NoError(t, err)
	t.Cleanup(func() { p.Stop(context.Background()) })
	if natsURL == "" {
		require.Equal(t, "postgres", p.Mode)
	} else {
		require.Equal(t, "nats", p.Mode)
	}
	require.NoError(t, p.Ready(context.Background()))

	// The "click": a span whose traceparent travels with the event in the outbox.
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 1200000, "USD", 36, false)
	step := testkit.AddStep(t, pool, req, 1, "it", org.Daniel, "pending", time.Now())
	ctx, click := tp.Tracer("http").Start(context.Background(), "POST /requests/submit")
	testkit.InTx(t, pool, func(tx pgxTx) {
		ref := map[string]any{"request_id": req.ID, "number": req.Number, "revision_id": req.RevisionID, "total_usd_minor": 43200000}
		for _, e := range []cloudevent.Event{
			testkit.Event(t, cloudevent.RequestSubmitted, req.ID, ref),
			testkit.Event(t, cloudevent.StepActivated, req.ID, map[string]any{"request_id": req.ID, "number": req.Number, "step_id": step, "approver_id": org.Daniel, "kind": "it"}),
		} {
			testkit.Must(t, outbox.Insert(ctx, tx, e))
		}
	})
	click.End()

	// notifier: requester told it is submitted, Daniel asked to approve
	require.Eventually(t, func() bool { return box.count() == 2 }, 15*time.Second, 50*time.Millisecond)
	tos := []string{}
	for _, m := range box.sent {
		tos = append(tos, m.To)
	}
	require.ElementsMatch(t, []string{"leila.kabila@orvane.example", "daniel.reyes@orvane.example"}, tos)
	// projector
	require.Eventually(t, func() bool {
		return testkit.Count(t, pool, `SELECT count(*) FROM spend_facts WHERE request_id=$1`, req.ID) == 1
	}, 15*time.Second, 50*time.Millisecond)
	// escalator consumer scheduled the delayed River jobs
	require.Eventually(t, func() bool {
		return testkit.Count(t, pool, `SELECT count(*) FROM river_job WHERE kind='preflight.escalation_check' AND args->>'step_id'=$1`, step) == 3
	}, 15*time.Second, 50*time.Millisecond)
	// every event was recorded as processed once per consumer
	require.Eventually(t, func() bool {
		return testkit.Count(t, pool, `SELECT count(*) FROM processed_events WHERE consumer='notifier'`) == 2
	}, 15*time.Second, 50*time.Millisecond)
	require.Eventually(t, func() bool {
		return testkit.Count(t, pool, `SELECT count(*) FROM outbox WHERE published_at IS NULL`) == 0
	}, 10*time.Second, 50*time.Millisecond)

	// click to email: the consumer spans are in the click's trace
	require.Eventually(t, func() bool {
		n := 0
		for _, s := range exp.GetSpans() {
			if strings.HasPrefix(s.Name, "consume ") && s.SpanContext.TraceID() == click.SpanContext().TraceID() {
				n++
			}
		}
		return n >= 4 // notifier x2, projector, escalator, sse, metrics: at least the four main ones
	}, 10*time.Second, 50*time.Millisecond, "consumer spans join the originating trace")

	// HTTP surface
	call := func(method, path, user, token string, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if user != "" {
			r.Header.Set("X-User", user)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := app.Test(r, fiber.TestConfig{Timeout: 20 * time.Second})
		require.NoError(t, err)
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	code, body := call("GET", "/api/v1/admin/dead-letters", org.Karim, "", "")
	require.Equal(t, 200, code, body)
	require.Equal(t, "[]", strings.TrimSpace(body))
	code, _ = call("GET", "/scim/v2/ServiceProviderConfig", "", "tok", "")
	require.Equal(t, 200, code)
	code, _ = call("GET", "/scim/v2/Users", "", "", "")
	require.Equal(t, 401, code)
	code, body = call("GET", "/api/v1/admin/scim-status", org.Karim, "", "")
	require.Equal(t, 200, code, body)
	code, body = call("GET", "/api/v1/notifications", org.Daniel, "", "")
	require.Equal(t, 200, code)
	require.Contains(t, body, "Approval needed")
	code, body = call("GET", "/api/v1/requests/"+req.ID+"/receipts", org.Leila, "", "")
	require.Equal(t, 200, code, body)
	code, _ = call("POST", "/api/v1/requests/"+req.ID+"/seen", org.Daniel, "", "")
	require.Equal(t, 200, code)
	code, _ = call("POST", "/api/v1/requests/"+req.ID+"/seen", org.Omar, "", "")
	require.Equal(t, 404, code, "an unrelated user cannot even tell the request exists")
	code, body = call("POST", "/api/v1/admin/projections/rebuild", org.Karim, "", "{}")
	require.Equal(t, 202, code, body)
	require.Contains(t, body, `"totals_match":true`)
	code, body = call("POST", "/api/v1/admin/jobs/renewals/run", org.Karim, "", `{"within_days":400}`)
	require.Equal(t, 200, code, body)
}

func TestStartPostgresOnlyMode(t *testing.T) { run(t, "") }
func TestStartNATSMode(t *testing.T)         { run(t, dbtest.NATS(t)) }

type pgxTx = pgx.Tx
