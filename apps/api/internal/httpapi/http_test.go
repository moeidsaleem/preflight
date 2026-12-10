package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/httpapi"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/seed"
)

func TestMain(m *testing.M) {
	code := m.Run()
	dbtest.Terminate()
	_ = code
}

type env struct {
	srv  *httpapi.Server
	t    *testing.T
	f    *fiber.App
	app  *app.App
	ids  map[string]string
	cats map[string]string
	prj  map[string]string
	clk  *clock.Fake
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	ids, err := seed.Base(ctx, tx, "2026-12-01", 3)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))
	cfg := config.Config{DevAuth: true, DemoMode: true, PublicURL: "http://localhost:8080", SessionSecret: "test-secret-test-secret-test-secret", StorageDir: t.TempDir()}
	clk := clock.NewFake(time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC))
	a := app.New(pool, cfg, clk)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := &httpapi.Server{App: a, Cfg: cfg, Pool: pool, Log: log, Auth: httpapi.NewAuthenticator(ctx, a, cfg, log)}
	f := fiber.New(fiber.Config{ErrorHandler: srv.ErrorHandler})
	srv.Routes(f)
	e := &env{srv: srv, t: t, f: f, app: a, ids: ids, clk: clk, cats: map[string]string{}, prj: map[string]string{}}
	rows, err := pool.Query(ctx, `SELECT code, id::text FROM categories`)
	require.NoError(t, err)
	for rows.Next() {
		var c, id string
		require.NoError(t, rows.Scan(&c, &id))
		e.cats[c] = id
	}
	rows.Close()
	rows, err = pool.Query(ctx, `SELECT code, id::text FROM projects`)
	require.NoError(t, err)
	for rows.Next() {
		var c, id string
		require.NoError(t, rows.Scan(&c, &id))
		e.prj[c] = id
	}
	rows.Close()
	return e
}

type resp struct {
	Status int
	Header http.Header
	Raw    []byte
}

func (r resp) JSON(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(r.Raw, &m), string(r.Raw))
	return m
}

func (e *env) do(user, method, path string, body any, hdr map[string]string) resp {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != "" {
		req.Header.Set("X-Dev-User", user)
	}
	if method != "GET" && hdr["Idempotency-Key"] == "" && hdr["no-key"] == "" {
		req.Header.Set("Idempotency-Key", uuid.NewString())
	}
	for k, v := range hdr {
		if k != "no-key" {
			req.Header.Set(k, v)
		}
	}
	res, err := e.f.Test(req, fiber.TestConfig{Timeout: 20 * time.Second})
	require.NoError(e.t, err)
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(res.Body)
	e.checkContract(req, res, raw)
	return resp{Status: res.StatusCode, Header: res.Header, Raw: raw}
}

func (e *env) newRequest(user string, mod func(map[string]any)) map[string]any {
	e.t.Helper()
	body := map[string]any{"title": "Starlink backhaul for Kolwezi", "category_id": e.cats["PRO"], "amount": map[string]any{"amount_minor": 90000, "currency": "USD"},
		"term_months": 1, "no_quote_reason": "Supplier issues none"}
	if mod != nil {
		mod(body)
	}
	r := e.do(user, "POST", "/api/v1/requests", body, nil)
	require.Equal(e.t, 201, r.Status, string(r.Raw))
	d := r.JSON(e.t)
	sub := e.do(user, "POST", "/api/v1/requests/"+d["id"].(string)+"/submit", nil, map[string]string{"If-Match": "1"})
	require.Equal(e.t, 200, sub.Status, string(sub.Raw))
	return sub.JSON(e.t)
}

func pendingStep(t *testing.T, d map[string]any) map[string]any {
	for _, s := range d["steps"].([]any) {
		m := s.(map[string]any)
		if m["status"] == "pending" && m["superseded"] == false {
			return m
		}
	}
	t.Fatalf("no pending step: %v", d["steps"])
	return nil
}

func ver(d map[string]any) string { return jsonNum(d["version"]) }

func jsonNum(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestEveryChangeNeedsAnIdempotencyKey(t *testing.T) {
	e := newEnv(t)
	r := e.do("lucas.mbeki", "POST", "/api/v1/requests", map[string]any{}, map[string]string{"no-key": "1"})
	require.Equal(t, 422, r.Status)
	require.Equal(t, "application/problem+json", r.Header.Get("Content-Type"))
	require.Equal(t, "idempotency_key_required", r.JSON(t)["type"])
}

func TestUnauthenticatedIs401Problem(t *testing.T) {
	e := newEnv(t)
	r := e.do("", "GET", "/api/v1/me", nil, nil)
	require.Equal(t, 401, r.Status)
	require.Equal(t, "unauthenticated", r.JSON(t)["type"])
}

func TestDoubleTapApprovesOnce(t *testing.T) {
	e := newEnv(t)
	d := e.newRequest("lucas.mbeki", nil)
	step := pendingStep(t, d)
	key := uuid.NewString()
	hdr := map[string]string{"Idempotency-Key": key, "If-Match": ver(d)}
	body := map[string]any{"revision_hash": d["revision"].(map[string]any)["content_hash"]}
	url := "/api/v1/approvals/" + step["id"].(string) + "/approve"
	var wg sync.WaitGroup
	results := make([]resp, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = e.do("emmanuel.kabila", "POST", url, body, hdr)
		}(i)
	}
	wg.Wait()
	for _, r := range results {
		require.Equal(t, 200, r.Status, string(r.Raw))
	}
	require.Equal(t, results[0].JSON(t)["version"], results[1].JSON(t)["version"], "both taps see the same outcome")
	require.True(t, results[0].Header.Get("Idempotent-Replay") == "true" || results[1].Header.Get("Idempotent-Replay") == "true", "one of them was a replay")
	var n int
	require.NoError(t, e.app.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action='step.approved'`).Scan(&n))
	require.Equal(t, 1, n, "one approval recorded, not two")
	var ev int
	require.NoError(t, e.app.Pool.QueryRow(context.Background(), `SELECT count(*) FROM outbox WHERE type LIKE '%step_approved%'`).Scan(&ev))
	require.Equal(t, 1, ev)
}

func TestSameKeyDifferentBodyIs422(t *testing.T) {
	e := newEnv(t)
	key := uuid.NewString()
	a := e.do("lucas.mbeki", "POST", "/api/v1/requests", map[string]any{"title": "One", "category_id": e.cats["PRO"], "amount": map[string]any{"amount_minor": 100, "currency": "USD"}}, map[string]string{"Idempotency-Key": key})
	require.Equal(t, 201, a.Status, string(a.Raw))
	b := e.do("lucas.mbeki", "POST", "/api/v1/requests", map[string]any{"title": "Two", "category_id": e.cats["PRO"], "amount": map[string]any{"amount_minor": 100, "currency": "USD"}}, map[string]string{"Idempotency-Key": key})
	require.Equal(t, 422, b.Status)
	require.Equal(t, "idempotency_conflict", b.JSON(t)["type"])
	again := e.do("lucas.mbeki", "POST", "/api/v1/requests", map[string]any{"title": "One", "category_id": e.cats["PRO"], "amount": map[string]any{"amount_minor": 100, "currency": "USD"}}, map[string]string{"Idempotency-Key": key})
	require.Equal(t, 201, again.Status)
	require.Equal(t, a.JSON(t)["id"], again.JSON(t)["id"], "a retry returns the same draft, not a second one")
}

func TestStaleVersionIs412AndHashMismatchIs412(t *testing.T) {
	e := newEnv(t)
	d := e.newRequest("lucas.mbeki", nil)
	step := pendingStep(t, d)
	url := "/api/v1/approvals/" + step["id"].(string) + "/approve"
	r := e.do("emmanuel.kabila", "POST", url, map[string]any{}, map[string]string{"If-Match": "99"})
	require.Equal(t, 412, r.Status)
	require.Equal(t, "stale_version", r.JSON(t)["type"])
	r = e.do("emmanuel.kabila", "POST", url, map[string]any{"revision_hash": "nope"}, map[string]string{"If-Match": ver(d)})
	require.Equal(t, 412, r.Status)
	require.Equal(t, "stale_revision", r.JSON(t)["type"])
	r = e.do("emmanuel.kabila", "POST", url, map[string]any{}, map[string]string{"no-key": "1", "If-Match": ver(d)})
	require.Equal(t, 422, r.Status)
	r = e.do("emmanuel.kabila", "POST", url, map[string]any{}, nil)
	require.Equal(t, 428, r.Status, "If-Match is required")
}

func TestRejectWithoutReason(t *testing.T) {
	e := newEnv(t)
	d := e.newRequest("lucas.mbeki", nil)
	step := pendingStep(t, d)
	url := "/api/v1/approvals/" + step["id"].(string) + "/reject"
	r := e.do("emmanuel.kabila", "POST", url, map[string]any{"reason": ""}, map[string]string{"If-Match": ver(d)})
	require.Equal(t, 422, r.Status)
	require.Equal(t, "reason_required", r.JSON(t)["type"])
	r = e.do("emmanuel.kabila", "POST", url, map[string]any{"reason": "Not this quarter"}, map[string]string{"If-Match": ver(d)})
	require.Equal(t, 200, r.Status, string(r.Raw))
	got := e.do("lucas.mbeki", "GET", "/api/v1/requests/"+d["id"].(string), nil, nil).JSON(t)
	require.Equal(t, "rejected", got["status"])
	require.Equal(t, "Not this quarter", got["rejection_reason"])
}

func TestSensitiveRequestsAreHiddenInTheAPI(t *testing.T) {
	e := newEnv(t)
	d := e.newRequest("lucas.mbeki", func(b map[string]any) { b["title"] = "Severance advice for a site manager" })
	id := d["id"].(string)
	require.NotContains(t, d, "sensitive", "the flag is parked: not in the API")
	// restricted before the flag was parked
	e.restrict(id)
	for who, want := range map[string]int{"lucas.mbeki": 200, "emmanuel.kabila": 200, "tom.becker": 200, "nadia.frost": 200,
		"priya.nair": 404, "karim.saleh": 404, "elena.petrova": 404, "hassan.idris": 404} {
		r := e.do(who, "GET", "/api/v1/requests/"+id, nil, nil)
		require.Equal(t, want, r.Status, "%s: %.200s", who, string(r.Raw))
	}
	// Priya is above Lucas in the line and heads Operations, and still cannot find it in lists or search
	for _, q := range []string{"/api/v1/requests?scope=team&q=severance", "/api/v1/requests?scope=department", "/api/v1/requests?q=severance", "/api/v1/requests"} {
		list := e.do("priya.nair", "GET", q, nil, nil).JSON(t)
		require.Empty(t, list["items"], q)
	}
	list := e.do("tom.becker", "GET", "/api/v1/requests?q=severance", nil, nil).JSON(t)
	require.Len(t, list["items"], 1)
	// the audit trail is complete for the auditor but carries no content
	aud := e.do("elena.petrova", "GET", "/api/v1/audit?request_id="+id, nil, nil)
	require.Equal(t, 200, aud.Status)
	require.NotContains(t, string(aud.Raw), "Severance", "no content leaks through the audit log")
	require.Contains(t, string(aud.Raw), "redacted")
	// totals and the by-project tables of people who cannot see it leave it out
	r := e.do("priya.nair", "GET", "/api/v1/dashboard/summary", nil, nil).JSON(t)
	require.EqualValues(t, 0, r["totals"].(map[string]any)["request_count"])
	r = e.do("tom.becker", "GET", "/api/v1/dashboard/summary", nil, nil).JSON(t)
	require.EqualValues(t, 1, r["totals"].(map[string]any)["request_count"])
}

func TestAuditVerifyDetectsEditsAndTheDemoEndpointsAreGone(t *testing.T) {
	e := newEnv(t)
	d := e.newRequest("lucas.mbeki", nil)
	step := pendingStep(t, d)
	r := e.do("emmanuel.kabila", "POST", "/api/v1/approvals/"+step["id"].(string)+"/approve", map[string]any{}, map[string]string{"If-Match": ver(d)})
	require.Equal(t, 200, r.Status, string(r.Raw))
	v := e.do("elena.petrova", "GET", "/api/v1/audit/verify", nil, nil).JSON(t)
	require.Equal(t, true, v["ok"])
	require.GreaterOrEqual(t, v["checked"].(float64), float64(3))
	for _, path := range []string{"/api/v1/demo/tamper-audit", "/api/v1/demo/untamper-audit", "/api/v1/demo/untamper"} {
		require.Equal(t, 404, e.do("karim.saleh", "POST", path, map[string]any{}, nil).Status, path+": no live tamper endpoint")
	}
	// the only way to change a row is with the owner login and the trigger off (scripts/audit-tamper-demo.sh does the same locally)
	ctx := context.Background()
	_, err := e.srv.Pool.Exec(ctx, `ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update`)
	require.NoError(t, err)
	var seq int64
	var original string
	require.NoError(t, e.srv.Pool.QueryRow(ctx, `SELECT seq, summary FROM audit_log ORDER BY seq DESC OFFSET 1 LIMIT 1`).Scan(&seq, &original))
	_, err = e.srv.Pool.Exec(ctx, `UPDATE audit_log SET summary = summary || ' (edited by hand)' WHERE seq = $1`, seq)
	require.NoError(t, err)
	v = e.do("elena.petrova", "GET", "/api/v1/audit/verify", nil, nil).JSON(t)
	require.Equal(t, false, v["ok"], "a changed row is noticed")
	require.EqualValues(t, seq, v["first_bad_seq"])
	_, err = e.srv.Pool.Exec(ctx, `UPDATE audit_log SET summary = $2 WHERE seq = $1`, seq, original)
	require.NoError(t, err)
	_, err = e.srv.Pool.Exec(ctx, `ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_update`)
	require.NoError(t, err)
	v = e.do("elena.petrova", "GET", "/api/v1/audit/verify", nil, nil).JSON(t)
	require.Equal(t, true, v["ok"])
	csv := e.do("elena.petrova", "GET", "/api/v1/audit/export.csv", nil, nil)
	require.Equal(t, 200, csv.Status)
	require.Contains(t, csv.Header.Get("Content-Type"), "text/csv")
	require.Contains(t, string(csv.Raw), "request.submitted")
	require.Equal(t, 403, e.do("lucas.mbeki", "GET", "/api/v1/audit", nil, nil).Status)
}

func TestMeAndDemoPeople(t *testing.T) {
	e := newEnv(t)
	me := e.do("nadia.frost", "GET", "/api/v1/me", nil, nil)
	require.Equal(t, 200, me.Status, string(me.Raw))
	require.Contains(t, me.JSON(t)["roles"], "coo")
	people := e.do("", "GET", "/api/v1/demo/people", nil, nil)
	require.Equal(t, 200, people.Status)
	require.Contains(t, string(people.Raw), "nadia.frost@orvane.example")
}

func TestConcurrentApprovalsKeepTheAuditChainIntact(t *testing.T) {
	e := newEnv(t)
	type job struct{ step, version, hash, who string }
	var jobs []job
	for i := 0; i < 12; i++ {
		d := e.newRequest("lucas.mbeki", func(b map[string]any) { b["title"] = "Parallel request " + string(rune('A'+i)) })
		jobs = append(jobs, job{pendingStep(t, d)["id"].(string), ver(d), d["revision"].(map[string]any)["content_hash"].(string), "emmanuel.kabila"})
	}
	var wg sync.WaitGroup
	codes := make([]int, len(jobs))
	for i, j := range jobs {
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			r := e.do(j.who, "POST", "/api/v1/approvals/"+j.step+"/approve", map[string]any{"revision_hash": j.hash}, map[string]string{"If-Match": j.version})
			codes[i] = r.Status
		}(i, j)
	}
	wg.Wait()
	for i, c := range codes {
		require.Equal(t, 200, c, "approval %d", i)
	}
	v, err := e.app.VerifyAudit(context.Background())
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
	var n int
	require.NoError(t, e.app.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action='step.approved'`).Scan(&n))
	require.Equal(t, 12, n)
}

func TestVersionSaysWhenItIsTheDemoEnvironment(t *testing.T) {
	e := newEnv(t)
	e.srv.Build = httpapi.BuildInfo{Version: "x", Commit: "abc", BuiltAt: "now", Bus: "postgres"}.WithDemo(true)
	body := e.do("", "GET", "/api/v1/version", nil, nil).JSON(t)
	require.Equal(t, "Reviewer demo environment", body["environment"])
	require.Equal(t, true, body["demo_mode"])
	e.srv.Build = httpapi.BuildInfo{Version: "x", Commit: "abc", BuiltAt: "now", Bus: "postgres"}.WithDemo(false)
	body = e.do("", "GET", "/api/v1/version", nil, nil).JSON(t)
	_, has := body["environment"]
	require.False(t, has)
	_, has = body["demo_mode"]
	require.False(t, has)
}

// restrict marks a request as it could be marked before the sensitive flag was parked.
func (e *env) restrict(id string) {
	_, err := e.srv.Pool.Exec(context.Background(), `UPDATE requests SET sensitive=true WHERE id=$1`, id)
	require.NoError(e.t, err)
}

// A cover's decision on a restricted request answers 200 with the outcome only, within the contract.
func TestCoverDecisionOnARestrictedRequestAnswersWithinTheContract(t *testing.T) {
	e := newEnv(t)
	now := e.clk.Now()
	r := e.do("nadia.frost", "POST", "/api/v1/delegations", map[string]any{"delegate_id": e.ids["omar.haddad"], "starts_at": now.Add(-time.Hour).Format(time.RFC3339), "ends_at": now.Add(48 * time.Hour).Format(time.RFC3339)}, nil)
	require.Equal(t, 201, r.Status, string(r.Raw))
	d := e.newRequest("priya.nair", func(b map[string]any) {
		b["title"] = "Severance advice for a site manager"
		b["amount"] = map[string]any{"amount_minor": 600000, "currency": "USD"}
	})
	id := d["id"].(string)
	e.restrict(id)
	got := e.do("omar.haddad", "GET", "/api/v1/requests/"+id, nil, nil)
	require.Equal(t, 200, got.Status, string(got.Raw))
	cur := got.JSON(t)
	r = e.do("omar.haddad", "POST", "/api/v1/approvals/"+pendingStep(t, cur)["id"].(string)+"/approve", map[string]any{"confirm_hold": true}, map[string]string{"If-Match": ver(cur)})
	require.Equal(t, 200, r.Status, string(r.Raw))
	require.NotContains(t, string(r.Raw), "Severance")
	require.Equal(t, "approved", r.JSON(t)["status"])
	require.Equal(t, 404, e.do("omar.haddad", "GET", "/api/v1/requests/"+id, nil, nil).Status)
}
