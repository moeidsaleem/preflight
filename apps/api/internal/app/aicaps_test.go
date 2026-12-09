package app_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/moeidsaleem/preflight/apps/api/internal/ai"
	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
)

// doc returns a PDF-looking file that no other test has sent, so the extract cache never answers for it.
func doc() []byte { return []byte("%PDF-1.4\n% " + uuid.NewString() + "\n") }

type failingReader struct{ calls int }

func (f *failingReader) Extract(context.Context, []byte, string, string) (*ai.Extraction, error) {
	f.calls++
	return nil, ai.ErrUpstream
}

func (w *world) withAI() { w.app.AI = ai.NewService(ai.NewMock(), nil, nil) }

func (w *world) reads(scope string) int {
	w.t.Helper()
	var n int
	err := w.pool.QueryRow(w.ctx, `SELECT reads FROM ai_read_usage WHERE scope=$1 AND day=$2`, scope, w.clk.Now().UTC().Format("2006-01-02")).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0
	}
	require.NoError(w.t, err)
	return n
}

func capProblem(t *testing.T, err error) *app.Problem {
	t.Helper()
	var p *app.Problem
	require.ErrorAs(t, err, &p)
	require.Equal(t, http.StatusTooManyRequests, p.Status, p.Error())
	return p
}

func TestAIReadUserCapBoundary(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	u := w.user("lucas.mbeki")
	for i := 1; i <= 20; i++ {
		_, err := w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
		require.NoError(t, err, "read %d is inside the cap", i)
	}
	_, err := w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
	p := capProblem(t, err)
	require.Equal(t, "ai_read_cap_user", p.Code)
	require.Equal(t, "user", p.Scope)
	require.Equal(t, 20, p.Limit)
	require.Contains(t, p.Detail, "20")
	require.Equal(t, 20, w.reads("user:"+u.ID), "the refused read is not counted")
	require.Equal(t, 20, w.reads("global"), "a user refused by their own cap leaves no trace on the global count")

	other := w.user("tom.becker")
	_, err = w.app.ExtractOnly(w.ctx, other, "q.pdf", doc())
	require.NoError(t, err, "one person's cap does not stop another")
}

func TestAIReadGlobalCap(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	w.app.Cfg.AIReadsGlobalPerDay = 5
	a, b, c := w.user("lucas.mbeki"), w.user("tom.becker"), w.user("sofia.marin")
	for i := 0; i < 3; i++ {
		_, err := w.app.ExtractOnly(w.ctx, a, "q.pdf", doc())
		require.NoError(t, err)
	}
	for i := 0; i < 2; i++ {
		_, err := w.app.ExtractOnly(w.ctx, b, "q.pdf", doc())
		require.NoError(t, err)
	}
	_, err := w.app.ExtractOnly(w.ctx, c, "q.pdf", doc())
	p := capProblem(t, err)
	require.Equal(t, "ai_read_cap_global", p.Code)
	require.Equal(t, "global", p.Scope)
	require.Equal(t, 5, p.Limit)
	require.Equal(t, 5, w.reads("global"))
	require.Zero(t, w.reads("user:"+c.ID), "the user's own count is rolled back with the refused read")
}

func TestAIReadRetryWithSameKeyCountsOnce(t *testing.T) {
	w := newWorld(t)
	f := &failingReader{} // a failed read is never cached, so the retry really reaches the provider again
	w.app.AI = ai.NewService(f, nil, nil)
	u := w.user("lucas.mbeki")
	file := doc()
	ctx := app.ContextWithIdempotencyKey(w.ctx, uuid.NewString())
	_, err := w.app.ExtractOnly(ctx, u, "q.pdf", file)
	require.Error(t, err)
	_, err = w.app.ExtractOnly(ctx, u, "q.pdf", file)
	require.Error(t, err)
	require.Equal(t, 2, f.calls)
	require.Equal(t, 1, w.reads("user:"+u.ID))
	require.Equal(t, 1, w.reads("global"))

	_, err = w.app.ExtractOnly(app.ContextWithIdempotencyKey(w.ctx, uuid.NewString()), u, "q.pdf", file)
	require.Error(t, err)
	require.Equal(t, 2, w.reads("user:"+u.ID), "a new key is a new read")
}

func TestAIReadRetryAtCapIsStillServed(t *testing.T) {
	w := newWorld(t)
	f := &failingReader{}
	w.app.AI = ai.NewService(f, nil, nil)
	w.app.Cfg.AIReadsPerUserPerDay = 1
	u := w.user("lucas.mbeki")
	file := doc()
	ctx := app.ContextWithIdempotencyKey(w.ctx, uuid.NewString())
	_, err := w.app.ExtractOnly(ctx, u, "q.pdf", file)
	require.Error(t, err)
	_, err = w.app.ExtractOnly(ctx, u, "q.pdf", file)
	require.Equal(t, 2, f.calls, "the same read, retried, is not a second read and must not be refused by its own count")
	var p *app.Problem
	require.False(t, errors.As(err, &p) && p.Status == http.StatusTooManyRequests)
}

func TestReusedKeyWithADifferentFileIsANewRead(t *testing.T) {
	w := newWorld(t)
	f := &failingReader{} // the request fails after the read, so nothing is cached and no idempotency key is kept
	w.app.AI = ai.NewService(f, nil, nil)
	w.app.Cfg.StorageDir = t.TempDir()
	tom := w.user("tom.becker")
	ctx := app.ContextWithIdempotencyKey(w.ctx, uuid.NewString())
	a, b := doc(), doc()

	_, _ = w.app.UploadInvoice(ctx, tom, "a.pdf", a)
	require.Equal(t, 1, w.reads("user:"+tom.ID))

	_, _ = w.app.ExtractOnly(ctx, tom, "b.pdf", b)
	require.Equal(t, 2, w.reads("user:"+tom.ID), "key K with file B after file A: a new read, counted")
	require.Equal(t, 2, w.reads("global"))

	_, _ = w.app.ExtractOnly(ctx, tom, "a.pdf", a)
	_, _ = w.app.UploadInvoice(ctx, tom, "a.pdf", a)
	_, _ = w.app.ExtractOnly(ctx, tom, "b.pdf", b)
	require.Equal(t, 2, w.reads("user:"+tom.ID), "key K with file A or B again: not counted again")
	require.Equal(t, 5, f.calls, "every attempt did reach the provider")
}

func TestAIReadCapResetsAtUTCMidnight(t *testing.T) {
	w := newWorld(t) // 2026-12-08 09:00 UTC
	w.withAI()
	w.app.Cfg.AIReadsPerUserPerDay = 2
	u := w.user("lucas.mbeki")
	for i := 0; i < 2; i++ {
		_, err := w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
		require.NoError(t, err)
	}
	_, err := w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
	p := capProblem(t, err)
	require.Equal(t, 15*3600, p.RetryAfter, "09:00 UTC to the next midnight")
	require.Equal(t, "2026-12-09T00:00:00Z", p.ResetsAt)

	w.clk.Set(time.Date(2026, 12, 8, 23, 59, 59, 0, time.UTC))
	_, err = w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
	p = capProblem(t, err)
	require.Equal(t, 1, p.RetryAfter)

	w.clk.Set(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	_, err = w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
	require.NoError(t, err, "a new UTC day starts at zero")
	require.Equal(t, 1, w.reads("user:"+u.ID))
}

func TestAIReadsThatNeverReachTheProviderAreNotCounted(t *testing.T) {
	w := newWorld(t)
	u := w.user("lucas.mbeki")

	_, err := w.app.ExtractOnly(w.ctx, u, "q.pdf", doc()) // AI is off
	require.Error(t, err)
	w.withAI()
	_, err = w.app.ExtractOnly(w.ctx, u, "q.txt", []byte("not a pdf")) // rejected before reading
	require.Error(t, err)
	require.Zero(t, w.reads("user:"+u.ID))

	d := doc()
	_, err = w.app.ExtractOnly(w.ctx, u, "q.pdf", d)
	require.NoError(t, err)
	_, err = w.app.ExtractOnly(w.ctx, u, "q.pdf", d) // answered from the cache: no provider call
	require.NoError(t, err)
	require.Equal(t, 1, w.reads("user:"+u.ID))
}

func TestAIReadThatFailedAtTheProviderStillCounts(t *testing.T) {
	w := newWorld(t)
	f := &failingReader{}
	w.app.AI = ai.NewService(f, nil, nil)
	u := w.user("lucas.mbeki")
	_, err := w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
	require.Error(t, err)
	require.Equal(t, 1, f.calls)
	require.Equal(t, 1, w.reads("user:"+u.ID), "the provider was called, so the call may have been billed")
}

func TestAIReadCapsHoldUnderConcurrency(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	u := w.user("lucas.mbeki")
	const n = 45
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, capped := 0, 0
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
			mu.Lock()
			defer mu.Unlock()
			var p *app.Problem
			switch {
			case err == nil:
				ok++
			case errors.As(err, &p) && p.Status == http.StatusTooManyRequests:
				capped++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, 20, ok)
	require.Equal(t, n-20, capped)
	require.Equal(t, 20, w.reads("user:"+u.ID))
	require.Equal(t, 20, w.reads("global"))
}

func TestAIGlobalCapHoldsUnderConcurrencyAcrossUsers(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	w.app.Cfg.AIReadsGlobalPerDay = 7
	users := []app.User{w.user("lucas.mbeki"), w.user("tom.becker"), w.user("sofia.marin"), w.user("nadia.frost")}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := w.app.ExtractOnly(w.ctx, users[i%len(users)], "q.pdf", doc()); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	require.Equal(t, 7, ok)
	require.Equal(t, 7, w.reads("global"))
}

func TestAICapHitIsAuditedOncePerPersonPerDayAndChainStillVerifies(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	w.app.Cfg.AIReadsPerUserPerDay = 1
	u := w.user("lucas.mbeki")
	_, err := w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
	require.NoError(t, err)
	for i := 0; i < 3; i++ {
		_, err = w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
		_ = capProblem(t, err)
	}
	var n int
	var summary, scope string
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT count(*) FROM audit_log WHERE action='ai.read_cap_hit' AND actor_id=$1`, u.ID).Scan(&n))
	require.Equal(t, 1, n, "the first refusal of the day is audited; repeats only raise the counter")
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT summary, data->>'scope' FROM audit_log WHERE action='ai.read_cap_hit' AND actor_id=$1`, u.ID).Scan(&summary, &scope))
	require.Contains(t, summary, "Lucas")
	require.Equal(t, "user", scope)
	var hits int
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT hits FROM ai_read_cap_hits WHERE actor_id=$1 AND scope='user'`, u.ID).Scan(&hits))
	require.Equal(t, 3, hits)

	v, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
}

func TestAICapHitAuditSurvivesTheCallersRollback(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	w.app.Cfg.AIReadsPerUserPerDay = 1
	u := w.user("lucas.mbeki")
	_, err := w.app.ExtractOnly(w.ctx, u, "q.pdf", doc())
	require.NoError(t, err)

	// the HTTP idempotency middleware wraps the command in a transaction and rolls it back on a 4xx
	tx, err := w.pool.Begin(w.ctx)
	require.NoError(t, err)
	_, err = w.app.ExtractOnly(app.ContextWithTx(w.ctx, tx), u, "q.pdf", doc())
	_ = capProblem(t, err)
	require.NoError(t, tx.Rollback(w.ctx))

	var n int
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT count(*) FROM audit_log WHERE action='ai.read_cap_hit'`).Scan(&n))
	require.Equal(t, 1, n)
	require.Equal(t, 1, w.reads("user:"+u.ID), "the count is committed on its own, so a rolled-back caller cannot hand reads back")
}

func TestAIGlobalCapHitIsAuditedWithGlobalScope(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	w.app.Cfg.AIReadsGlobalPerDay = 1
	_, err := w.app.ExtractOnly(w.ctx, w.user("lucas.mbeki"), "q.pdf", doc())
	require.NoError(t, err)
	_, err = w.app.ExtractOnly(w.ctx, w.user("tom.becker"), "q.pdf", doc())
	_ = capProblem(t, err)
	var scope string
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT data->>'scope' FROM audit_log WHERE action='ai.read_cap_hit'`).Scan(&scope))
	require.Equal(t, "global", scope)
}

func TestAIReadMetrics(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	prev := otel.GetMeterProvider()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	defer otel.SetMeterProvider(prev)
	m, err := telemetry.NewMetrics()
	require.NoError(t, err)

	w := newWorld(t)
	w.withAI()
	w.app.Metrics = m
	w.app.Cfg.AIReadsPerUserPerDay = 2
	w.app.Cfg.AIReadsGlobalPerDay = 3
	a, b := w.user("lucas.mbeki"), w.user("tom.becker")
	for i := 0; i < 2; i++ {
		_, err := w.app.ExtractOnly(w.ctx, a, "q.pdf", doc())
		require.NoError(t, err)
	}
	_, err = w.app.ExtractOnly(w.ctx, a, "q.pdf", doc()) // user cap
	_ = capProblem(t, err)
	_, err = w.app.ExtractOnly(w.ctx, b, "q.pdf", doc()) // third read of the day
	require.NoError(t, err)
	_, err = w.app.ExtractOnly(w.ctx, b, "q.pdf", doc()) // global cap
	_ = capProblem(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(w.ctx, &rm))
	sums := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, mm := range sm.Metrics {
			s, ok := mm.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, dp := range s.DataPoints {
				if sc, ok := dp.Attributes.Value("scope"); ok {
					sums[mm.Name+"/"+sc.AsString()] += dp.Value
				} else {
					sums[mm.Name] += dp.Value
				}
			}
		}
	}
	require.Equal(t, int64(3), sums["preflight.ai.reads"])
	require.Equal(t, int64(1), sums["preflight.ai.cap_hits/user"])
	require.Equal(t, int64(1), sums["preflight.ai.cap_hits/global"])
}

func TestAIReadViaAttachmentAndInvoiceUploadIsCapped(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	w.app.Cfg.AIReadsPerUserPerDay = 1
	w.app.Cfg.StorageDir = t.TempDir()
	tom := w.user("tom.becker")
	_, err := w.app.UploadInvoice(w.ctx, tom, "inv.pdf", doc())
	require.NoError(t, err)
	_, err = w.app.UploadInvoice(w.ctx, tom, "inv.pdf", doc())
	_ = capProblem(t, err)
	var files int
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT count(*) FROM attachments`).Scan(&files))
	require.Equal(t, 1, files, "a refused upload stores nothing")

	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	lucas := w.user("lucas.mbeki")
	at, err := w.app.SaveAttachment(w.ctx, lucas, d.ID, "quote", "q.pdf", doc())
	require.NoError(t, err)
	require.Equal(t, "done", at.ExtractionStatus)
	// at the cap a quote is still stored, unread: the cap must never stop a request from being submitted
	at, err = w.app.SaveAttachment(w.ctx, lucas, d.ID, "quote", "q.pdf", doc())
	require.NoError(t, err)
	require.Equal(t, "failed", at.ExtractionStatus)
	require.Nil(t, at.Extraction)
	require.Equal(t, 1, w.reads("user:"+lucas.ID))
}

func TestSavingTheQuoteJustPrefilledDoesNotReadItAgain(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	w.app.Cfg.StorageDir = t.TempDir()
	lucas := w.user("lucas.mbeki")
	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	file := doc()
	_, err := w.app.ExtractOnly(w.ctx, lucas, "q.pdf", file) // the wizard prefill
	require.NoError(t, err)
	at, err := w.app.SaveAttachment(w.ctx, lucas, d.ID, "quote", "q.pdf", file) // the same file attached on review
	require.NoError(t, err)
	require.Equal(t, "done", at.ExtractionStatus)
	require.Equal(t, 1, w.reads("user:"+lucas.ID), "one file, one read")
}

func TestSeedingBypassesTheCaps(t *testing.T) {
	w := newWorld(t)
	w.withAI()
	w.app.Cfg.AIReadsPerUserPerDay = 1
	w.app.Cfg.StorageDir = t.TempDir()
	d := w.raise("lucas.mbeki", "PRO", usd(900), nil)
	lucas := w.user("lucas.mbeki")
	ctx := app.ContextWithoutAICaps(w.ctx)
	for i := 0; i < 3; i++ {
		_, err := w.app.SaveAttachment(ctx, lucas, d.ID, "quote", fmt.Sprintf("q%d.pdf", i), doc())
		require.NoError(t, err)
	}
	require.Zero(t, w.reads("user:"+lucas.ID))
}
