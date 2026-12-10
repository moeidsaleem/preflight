package httpapi_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/ai"
	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/httpapi"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/seed"
)

// A seeded Orvane: every read endpoint and most commands answer in the shape the contract promises.
func seededEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	ids, err := seed.Base(ctx, tx, now.AddDate(0, 0, -45).Format("2006-01-02"), 20)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))
	cfg := config.Config{DevAuth: true, DemoMode: true, PublicURL: "http://localhost:8080", SessionSecret: "test-secret-test-secret-test-secret", StorageDir: t.TempDir()}
	clk := clock.NewFake(now.AddDate(0, 0, -45))
	a := app.New(pool, cfg, clk)
	a.AI = ai.NewService(ai.NewMock(), nil, nil)
	cats, projs := map[string]string{}, map[string]string{}
	for q, m := range map[string]map[string]string{`SELECT code, id::text FROM categories`: cats, `SELECT code, id::text FROM projects`: projs} {
		rows, err := pool.Query(ctx, q)
		require.NoError(t, err)
		for rows.Next() {
			var k, v string
			require.NoError(t, rows.Scan(&k, &v))
			m[k] = v
		}
		rows.Close()
	}
	h := &seed.History{App: a, Clk: clk, Ctx: ctx, IDs: ids, Cats: cats, Proj: projs, Now: now}
	h.Plan()
	require.NoError(t, h.Run())
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := &httpapi.Server{App: a, Cfg: cfg, Pool: pool, Log: log, Auth: httpapi.NewAuthenticator(ctx, a, cfg, log)}
	f := fiber.New(fiber.Config{ErrorHandler: srv.ErrorHandler})
	srv.Routes(f)
	return &env{srv: srv, t: t, f: f, app: a, ids: ids, clk: clk, cats: cats, prj: projs}
}

func TestContractAgainstTheSeededOrg(t *testing.T) {
	e := seededEnv(t)
	get := func(user, path string) resp {
		r := e.do(user, "GET", path, nil, nil)
		require.Less(t, r.Status, 500, "%s %s: %s", user, path, r.Raw)
		return r
	}
	for _, p := range []string{"/me", "/users?q=nad", "/sites", "/fx-rates", "/categories", "/projects", "/projects?kind=trip", "/requests?limit=5", "/requests?scope=mine", "/requests?scope=team",
		"/requests?scope=department", "/requests?scope=waiting_for_me", "/requests?status=approved,paid", "/approvals", "/approvals?state=decided", "/delegations", "/delegations/candidates",
		"/finance/queue", "/finance/queue?stage=unpaid", "/dashboard/summary", "/dashboard/summary?group_by=project", "/dashboard/summary?group_by=trip", "/dashboard/summary?group_by=category",
		"/dashboard/summary?group_by=site", "/dashboard/brief", "/dashboard/map", "/audit?limit=5", "/audit/verify", "/admin/policies"} {
		for _, who := range []string{"nadia.frost", "tom.becker", "karim.saleh", "lucas.mbeki", "priya.nair", "elena.petrova"} {
			get(who, "/api/v1"+p)
		}
	}
	// one request in every state, as the people who can see it
	page := get("tom.becker", "/api/v1/requests?limit=200").JSON(t)
	seen := map[string]bool{}
	var sample []string
	for _, it := range page["items"].([]any) {
		m := it.(map[string]any)
		if !seen[m["status"].(string)] {
			seen[m["status"].(string)] = true
			sample = append(sample, m["id"].(string))
		}
	}
	require.GreaterOrEqual(t, len(sample), 10)
	for _, id := range sample {
		d := get("tom.becker", "/api/v1/requests/"+id)
		_ = d
		e.do("tom.becker", "POST", "/api/v1/requests/"+id+"/preview-route", map[string]any{}, nil)
		r := get("tom.becker", "/api/v1/requests/"+id+"/revisions/diff?from=1&to=1")
		_ = r
	}
	for _, p := range e.prj {
		get("nadia.frost", "/api/v1/projects/"+p)
	}
	// pending cards and the confirm screen
	cards := get("nadia.frost", "/api/v1/approvals").Raw
	require.Contains(t, string(cards), "sentence")
	// commands: draft, edit, upload, submit, comment, withdraw, clone
	cat := e.cats["PRO"]
	cr := e.do("lucas.mbeki", "POST", "/api/v1/requests", map[string]any{"title": "Contract check", "category_id": cat, "amount": map[string]any{"amount_minor": 120000, "currency": "USD"}, "term_months": 1}, nil)
	require.Equal(t, 201, cr.Status, string(cr.Raw))
	d := cr.JSON(t)
	id := d["id"].(string)
	req := e.upload("lucas.mbeki", "/api/v1/requests/"+id+"/attachments", "quote", "quote.pdf", []byte("%PDF-1.4\n1 0 obj\n<< >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n"))
	require.Equal(t, 201, req.Status, string(req.Raw))
	att := req.JSON(t)["id"].(string)
	get("lucas.mbeki", "/api/v1/attachments/"+att)
	dl := e.do("lucas.mbeki", "GET", "/api/v1/attachments/"+att+"/content", nil, nil)
	require.Equal(t, 200, dl.Status)
	up := e.do("lucas.mbeki", "PATCH", "/api/v1/requests/"+id, map[string]any{"title": "Contract check", "category_id": cat, "amount": map[string]any{"amount_minor": 120000, "currency": "USD"}, "term_months": 1, "quote_attachment_id": att}, map[string]string{"If-Match": "1"})
	require.Equal(t, 200, up.Status, string(up.Raw))
	sub := e.do("lucas.mbeki", "POST", "/api/v1/requests/"+id+"/submit", nil, map[string]string{"If-Match": jsonNum(up.JSON(t)["version"])})
	require.Equal(t, 200, sub.Status, string(sub.Raw))
	cm := e.do("lucas.mbeki", "POST", "/api/v1/requests/"+id+"/comments", map[string]any{"body": "Please look at this one first"}, nil)
	require.Equal(t, 201, cm.Status, string(cm.Raw))
	wd := e.do("lucas.mbeki", "POST", "/api/v1/requests/"+id+"/withdraw", map[string]any{"reason": "test"}, map[string]string{"If-Match": jsonNum(sub.JSON(t)["version"])})
	require.Equal(t, 200, wd.Status, string(wd.Raw))
	cl := e.do("lucas.mbeki", "POST", "/api/v1/requests/"+id+"/clone", nil, nil)
	require.Equal(t, 201, cl.Status, string(cl.Raw))
	// a higher figure on something approved: the linked new request
	var approved, owner string
	require.NoError(t, e.srv.Pool.QueryRow(context.Background(), `SELECT r.id::text, split_part(u.email,'@',1) FROM requests r JOIN users u ON u.id=r.requester_id
WHERE r.status='approved' AND r.owner_id=r.requester_id AND NOT EXISTS (SELECT 1 FROM requests n WHERE n.replaces_request_id=r.id) LIMIT 1`).Scan(&approved, &owner))
	fu := e.do(owner, "POST", "/api/v1/requests/"+approved+"/follow-up", nil, nil)
	require.Equal(t, 201, fu.Status, string(fu.Raw))
	require.NotNil(t, fu.JSON(t)["replaces"])
	// delegation, policy, categories, fx
	now := e.clk.Now()
	dr := e.do("nadia.frost", "POST", "/api/v1/delegations", map[string]any{"delegate_id": e.ids["omar.haddad"], "starts_at": now.Add(240 * time.Hour).Format(time.RFC3339), "ends_at": now.Add(288 * time.Hour).Format(time.RFC3339), "reason": "Leave"}, nil)
	require.Equal(t, 201, dr.Status, string(dr.Raw))
	require.Equal(t, 204, e.do("nadia.frost", "DELETE", "/api/v1/delegations/"+dr.JSON(t)["id"].(string), nil, nil).Status)
	pol := e.do("karim.saleh", "POST", "/api/v1/admin/policies", map[string]any{"note": "Raise the COO threshold", "config": map[string]any{"coo_threshold_usd_minor": 750000, "travel_threshold_usd_minor": 300000, "delegate_cap_usd_minor": 2500000}}, nil)
	require.Equal(t, 201, pol.Status, string(pol.Raw))
	require.Equal(t, 200, e.do("tom.becker", "PUT", "/api/v1/fx-rates", map[string]any{"currency": "KES", "usd_per_unit": "0.0078", "month": now.AddDate(0, 0, -now.Day()).Format("2006-01")}, nil).Status)
	// invoice upload with the mock reader
	inv := e.upload("tom.becker", "/api/v1/finance/invoices", "", "inv.pdf", []byte("%PDF-1.4\ninvoice INV-1 Fieldstone Geotechnical USD 12000\n%%EOF\n"))
	require.Equal(t, 201, inv.Status, string(inv.Raw))
	require.Equal(t, 200, e.do("karim.saleh", "GET", "/api/v1/audit/export.csv", nil, nil).Status)

	// the sample invoices find the approved requests seeded for them, and a person confirms the match
	for file, want := range map[string]string{"invoice-meridian-assay.pdf": "Assay verification", "invoice-dar-port-logistics.pdf": "Port handling", "invoice-highveld-safety.pdf": "Safety equipment restock"} {
		data, err := os.ReadFile(filepath.Join("..", "ai", "testdata", file))
		require.NoError(t, err)
		up := e.upload("tom.becker", "/api/v1/finance/invoices", "", file, data)
		require.Equal(t, 201, up.Status, string(up.Raw))
		body := up.JSON(t)
		matches := body["matches"].([]any)
		require.NotEmpty(t, matches, file)
		best := matches[0].(map[string]any)
		require.Contains(t, best["title"], want, "%s should match its request first: %v", file, best)
		require.Greater(t, best["score"].(float64), 0.6, file)
		if file == "invoice-meridian-assay.pdf" {
			att := body["attachment"].(map[string]any)["id"].(string)
			ok := e.do("tom.becker", "POST", "/api/v1/finance/invoices/"+att+"/matches/"+best["request_id"].(string), map[string]any{"decision": "confirm"}, nil)
			require.Equal(t, 200, ok.Status, string(ok.Raw))
			require.Equal(t, "invoiced", ok.JSON(t)["status"])
		}
	}
}

func (e *env) upload(user, path, kind, name string, data []byte) resp {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if kind != "" {
		_ = w.WriteField("kind", kind)
	}
	fw, _ := w.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = w.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Dev-User", user)
	req.Header.Set("Idempotency-Key", uuid.NewString())
	res, err := e.f.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	require.NoError(e.t, err)
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(res.Body)
	e.checkContract(req, res, raw)
	return resp{Status: res.StatusCode, Header: res.Header, Raw: raw}
}

var _ = fmt.Sprint
