package outbox_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/deadletter"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/outbox"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
)

func TestMain(m *testing.M) {
	code := m.Run()
	dbtest.Terminate()
	os.Exit(code)
}

type recorder struct {
	mu   sync.Mutex
	seen []string
	fail map[string]int // event type -> remaining failures
}

func (r *recorder) handle(ctx context.Context, ev cloudevent.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := r.fail[ev.Type]; n > 0 {
		r.fail[ev.Type] = n - 1
		return errors.New("boom")
	}
	r.seen = append(r.seen, ev.ID)
	return nil
}

func (r *recorder) ids() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.seen...)
}

func fastOpts(pool interface{}) bus.Options { return bus.Options{} }

func newInline(t *testing.T, rec *recorder, max int) (*bus.Inline, *deadletter.Store) {
	pool := dbtest.Pool(t)
	dl := deadletter.NewStore(pool)
	b := bus.NewInline(bus.Options{MaxAttempts: max, Backoff: func(int) time.Duration { return 0 }, Seen: bus.PGSeen{Pool: pool}, DeadLetters: dl})
	b.Register(bus.Consumer{Name: "rec", Types: []string{cloudevent.RequestSubmitted, cloudevent.StepApproved}, Handle: rec.handle})
	return b, dl
}

func TestInlineRelayDeliversOnceAndMarksPublished(t *testing.T) {
	pool := dbtest.Pool(t)
	rec := &recorder{}
	b := bus.NewInline(bus.Options{Seen: bus.PGSeen{Pool: pool}})
	b.Register(bus.Consumer{Name: "rec", Types: []string{cloudevent.RequestSubmitted}, Handle: rec.handle})
	ev := testkit.Event(t, cloudevent.RequestSubmitted, testkit.ID(), map[string]any{"request_id": "x"})
	testkit.Publish(t, pool, ev)

	r := &outbox.Relay{Pool: pool, Pub: b}
	n, err := r.Drain(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, []string{ev.ID}, rec.ids())

	n, err = r.Drain(context.Background())
	require.NoError(t, err)
	require.Zero(t, n, "published rows are not sent again")
	var published int
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT count(*) FROM outbox WHERE published_at IS NOT NULL`).Scan(&published))
	require.Equal(t, 1, published)
}

func TestDuplicateDeliveryIsEffectivelyOnce(t *testing.T) {
	rec := &recorder{}
	b, _ := newInline(t, rec, 3)
	ev := testkit.Event(t, cloudevent.RequestSubmitted, testkit.ID(), map[string]any{})
	for i := 0; i < 4; i++ { // at-least-once: the same event arrives four times
		require.NoError(t, b.Publish(context.Background(), ev))
	}
	require.Equal(t, []string{ev.ID}, rec.ids())
}

func TestRetriesThenDeadLetterThenReplay(t *testing.T) {
	rec := &recorder{fail: map[string]int{cloudevent.RequestSubmitted: 3}}
	b, dl := newInline(t, rec, 3)
	ctx := context.Background()
	ev := testkit.Event(t, cloudevent.RequestSubmitted, testkit.ID(), map[string]any{"request_id": "r1"})

	require.NoError(t, b.Publish(ctx, ev)) // 3 attempts fail -> dead letter, publish itself succeeds
	require.Empty(t, rec.ids())
	open, err := dl.List(ctx, false, 10)
	require.NoError(t, err)
	require.Len(t, open, 1)
	require.Equal(t, "rec", open[0].Consumer)
	require.Equal(t, 3, open[0].Attempts)
	require.Contains(t, open[0].Error, "boom")

	svc := &deadletter.Service{Store: dl, Bus: b}
	// the bug is fixed (no more failures programmed): replay processes the event and closes the record
	require.NoError(t, svc.Replay(ctx, open[0].ID))
	require.Equal(t, []string{ev.ID}, rec.ids())
	open, _ = dl.List(ctx, false, 10)
	require.Empty(t, open)
	all, _ := dl.List(ctx, true, 10)
	require.Len(t, all, 1)
	require.NotNil(t, all[0].ReplayedAt)
	require.Error(t, svc.Replay(ctx, all[0].ID), "a replayed record cannot be replayed twice")
}

func TestReplayThatStillFailsKeepsRecordOpen(t *testing.T) {
	rec := &recorder{fail: map[string]int{cloudevent.RequestSubmitted: 100}}
	b, dl := newInline(t, rec, 2)
	ctx := context.Background()
	ev := testkit.Event(t, cloudevent.RequestSubmitted, testkit.ID(), map[string]any{})
	require.NoError(t, b.Publish(ctx, ev))
	open, _ := dl.List(ctx, false, 10)
	require.Len(t, open, 1)
	svc := &deadletter.Service{Store: dl, Bus: b}
	require.Error(t, svc.Replay(ctx, open[0].ID))
	open, _ = dl.List(ctx, false, 10)
	require.Len(t, open, 1)
	require.NotNil(t, open[0].ReplayError)
}

func TestPanicInConsumerIsRetriedAndDeadLettered(t *testing.T) {
	pool := dbtest.Pool(t)
	dl := deadletter.NewStore(pool)
	b := bus.NewInline(bus.Options{MaxAttempts: 2, Backoff: func(int) time.Duration { return 0 }, Seen: bus.PGSeen{Pool: pool}, DeadLetters: dl})
	b.Register(bus.Consumer{Name: "p", Types: []string{cloudevent.RequestSubmitted}, Handle: func(context.Context, cloudevent.Event) error { panic("kaboom") }})
	require.NoError(t, b.Publish(context.Background(), testkit.Event(t, cloudevent.RequestSubmitted, testkit.ID(), map[string]any{})))
	open, _ := dl.List(context.Background(), false, 10)
	require.Len(t, open, 1)
	require.Contains(t, open[0].Error, "kaboom")
}

// flakyPub fails the first n publishes of every event, like a NATS outage.
type flakyPub struct {
	inner bus.Publisher
	mu    sync.Mutex
	fails map[string]int
	order []string
}

func (f *flakyPub) Publish(ctx context.Context, ev cloudevent.Event) error {
	f.mu.Lock()
	if f.fails[ev.ID] > 0 {
		f.fails[ev.ID]--
		f.mu.Unlock()
		return errors.New("nats down")
	}
	f.order = append(f.order, ev.ID)
	f.mu.Unlock()
	return f.inner.Publish(ctx, ev)
}
func (f *flakyPub) Ping(ctx context.Context) error { return nil }
func (f *flakyPub) Close()                         {}

func TestRelayKeepsOrderPerRequestWhenOneEventFails(t *testing.T) {
	pool := dbtest.Pool(t)
	rec := &recorder{}
	in := bus.NewInline(bus.Options{Seen: bus.PGSeen{Pool: pool}})
	in.Register(bus.Consumer{Name: "rec", Types: []string{cloudevent.RequestSubmitted, cloudevent.StepApproved}, Handle: rec.handle})

	reqA, reqB := testkit.ID(), testkit.ID()
	a1 := testkit.Event(t, cloudevent.RequestSubmitted, reqA, map[string]any{})
	a2 := testkit.Event(t, cloudevent.StepApproved, reqA, map[string]any{})
	b1 := testkit.Event(t, cloudevent.RequestSubmitted, reqB, map[string]any{})
	for _, e := range []cloudevent.Event{a1, a2, b1} {
		testkit.Publish(t, pool, e)
	}
	fp := &flakyPub{inner: in, fails: map[string]int{a1.ID: 1}}
	now := time.Now()
	clk := &stepClock{t: now}
	r := &outbox.Relay{Pool: pool, Pub: fp, Clock: clk, Backoff: func(int) time.Duration { return time.Minute }}
	_, err := r.Drain(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{b1.ID}, rec.ids(), "request B flows; A2 must not overtake the failed A1")

	clk.t = now.Add(2 * time.Minute) // backoff elapsed
	_, err = r.Drain(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{b1.ID, a1.ID, a2.ID}, rec.ids(), "request A arrives in order")
}

type stepClock struct{ t time.Time }

func (c *stepClock) Now() time.Time { return c.t }

func TestNATSOrderingAndRedeliveryEffectivelyOnce(t *testing.T) {
	pool := dbtest.Pool(t)
	url := dbtest.NATS(t)
	rec := &recorder{fail: map[string]int{cloudevent.StepApproved: 2}} // second event fails twice, then succeeds
	dl := deadletter.NewStore(pool)
	b, err := bus.NewNATS(url, bus.Options{MaxAttempts: 5, Backoff: func(int) time.Duration { return 10 * time.Millisecond }, Seen: bus.PGSeen{Pool: pool}, DeadLetters: dl})
	require.NoError(t, err)
	b.Register(bus.Consumer{Name: "rec", Types: []string{cloudevent.RequestSubmitted, cloudevent.StepApproved, cloudevent.RequestApproved}, Handle: rec.handle})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, b.Start(ctx))

	req := testkit.ID()
	e1 := testkit.Event(t, cloudevent.RequestSubmitted, req, map[string]any{})
	e2 := testkit.Event(t, cloudevent.StepApproved, req, map[string]any{})
	e3 := testkit.Event(t, cloudevent.RequestApproved, req, map[string]any{})
	for _, e := range []cloudevent.Event{e1, e2, e3} {
		require.NoError(t, b.Publish(ctx, e))
	}
	// Redelivery: the relay crashed after publishing and publishes e1 again (new JetStream message,
	// as happens past the dedupe window).
	dup := e1
	dup.Traceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	require.NoError(t, b.Publish(ctx, dup))
	b.Publish(ctx, e1) // same id inside the dedupe window: dropped by JetStream

	require.Eventually(t, func() bool { return len(rec.ids()) == 3 }, 10*time.Second, 20*time.Millisecond)
	time.Sleep(300 * time.Millisecond)
	require.Equal(t, []string{e1.ID, e2.ID, e3.ID}, rec.ids(), "in order, e2 retried before e3, e1 processed once")
}

func TestNATSDeadLetterGoesToStreamAndTable(t *testing.T) {
	pool := dbtest.Pool(t)
	url := dbtest.NATS(t)
	dl := deadletter.NewStore(pool)
	b, err := bus.NewNATS(url, bus.Options{MaxAttempts: 2, Backoff: func(int) time.Duration { return time.Millisecond }, Seen: bus.PGSeen{Pool: pool}, DeadLetters: dl})
	require.NoError(t, err)
	b.Register(bus.Consumer{Name: "bad", Types: []string{cloudevent.RequestSubmitted}, Handle: func(context.Context, cloudevent.Event) error { return errors.New("always") }})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, b.Start(ctx))
	require.NoError(t, b.Publish(ctx, testkit.Event(t, cloudevent.RequestSubmitted, testkit.ID(), map[string]any{})))
	require.Eventually(t, func() bool { n, _ := dl.CountOpen(ctx); return n == 1 }, 10*time.Second, 20*time.Millisecond)
	// and the DLQ stream holds it
	require.Eventually(t, func() bool {
		return streamCount(t, url, bus.StreamDLQ) == 1
	}, 5*time.Second, 50*time.Millisecond)
}

func TestConsumerSpanJoinsOriginatingTrace(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	defer func() { otel.SetTracerProvider(prevTP); otel.SetTextMapPropagator(prevProp) }()

	// "the click": a request span whose traceparent is stored with the event
	ctx, click := tp.Tracer("http").Start(context.Background(), "POST /approvals/x/approve")
	pool := dbtest.Pool(t)
	b := bus.NewInline(bus.Options{Seen: bus.PGSeen{Pool: pool}})
	b.Register(bus.Consumer{Name: "notifier", Types: []string{cloudevent.StepApproved}, Handle: func(context.Context, cloudevent.Event) error { return nil }})
	ev := testkit.Event(t, cloudevent.StepApproved, testkit.ID(), map[string]any{})
	testkit.InTx(t, pool, func(tx pgxTx) { testkit.Must(t, outbox.Insert(ctx, tx, ev)) })
	click.End()

	r := &outbox.Relay{Pool: pool, Pub: b}
	_, err := r.Drain(context.Background())
	require.NoError(t, err)

	var found bool
	for _, s := range exp.GetSpans() {
		if s.Name == "consume request.step_approved" {
			found = true
			require.Equal(t, click.SpanContext().TraceID(), s.SpanContext.TraceID(), "consumer span is in the click's trace")
		}
	}
	require.True(t, found)
}
