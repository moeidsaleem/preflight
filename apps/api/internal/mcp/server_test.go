package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type env struct {
	t      *testing.T
	fake   *fakeBackend
	ts     *httptest.Server
	signer *Signer
	log    *bytes.Buffer
}

func newEnv(t *testing.T) *env {
	f := newFake()
	users := map[string]Principal{}
	for id := range f.roles {
		users["tok-"+id] = Principal{UserID: id, Email: id + "@orvane.example", DisplayName: strings.ToUpper(id[:1]) + id[1:], Roles: f.roles[id]}
	}
	signer := NewSigner([]byte("0123456789abcdef0123456789abcdef"))
	buf := &bytes.Buffer{}
	srv := New(Config{Backend: f, Authenticator: fakeAuth{users}, Signer: signer, Logger: slog.New(slog.NewJSONHandler(buf, nil)),
		ResourceURL: "https://preflight.example/mcp", Issuer: "https://auth.example/realms/preflight"})
	mux := http.NewServeMux()
	mux.Handle("/mcp", srv.Handler())
	mux.Handle("/.well-known/oauth-protected-resource", srv.MetadataHandler())
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return &env{t: t, fake: f, ts: ts, signer: signer, log: buf}
}

type bearer struct{ tok string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.tok)
	return http.DefaultTransport.RoundTrip(r)
}

func (e *env) session(user string) *sdk.ClientSession {
	e.t.Helper()
	c := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, nil)
	cs, err := c.Connect(context.Background(), &sdk.StreamableClientTransport{Endpoint: e.ts.URL + "/mcp",
		HTTPClient: &http.Client{Transport: bearer{"tok-" + user}, Timeout: 10 * time.Second}, MaxRetries: -1}, nil)
	if err != nil {
		e.t.Fatalf("connect %s: %v", user, err)
	}
	e.t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// call returns the structured result, or the tool error text.
func (e *env) call(user, tool string, args map[string]any) (map[string]any, string) {
	e.t.Helper()
	res, err := e.session(user).CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return nil, "protocol: " + err.Error()
	}
	if res.IsError {
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*sdk.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return nil, sb.String()
	}
	b, _ := json.Marshal(res.StructuredContent)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m, ""
}

func TestAuthRequiredAndMetadata(t *testing.T) {
	e := newEnv(t)
	for _, hdr := range []string{"", "Bearer nope"} {
		req, _ := http.NewRequest("POST", e.ts.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if hdr != "" {
			req.Header.Set("Authorization", hdr)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Errorf("%q: status %d, want 401", hdr, resp.StatusCode)
		}
		if !strings.Contains(resp.Header.Get("WWW-Authenticate"), "oauth-protected-resource") {
			t.Errorf("%q: missing resource_metadata challenge: %q", hdr, resp.Header.Get("WWW-Authenticate"))
		}
	}
	resp, _ := http.Get(e.ts.URL + "/.well-known/oauth-protected-resource")
	b, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(b), "auth.example") {
		t.Fatalf("metadata: %s", b)
	}
}

func TestToolSchemas(t *testing.T) {
	e := newEnv(t)
	res, err := e.session("nadia").ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*sdk.Tool{}
	for _, tl := range res.Tools {
		byName[tl.Name] = tl
	}
	want := map[string][]string{
		"my_pending_approvals": nil, "get_request": {"request_id"}, "search_requests": nil,
		"spend_summary": {"group_by"}, "approve": {"request_id"}, "reject": {"request_id"},
	}
	if len(byName) != len(want) {
		t.Fatalf("tools: %v", len(byName))
	}
	for name, req := range want {
		tl := byName[name]
		if tl == nil {
			t.Fatalf("missing tool %s", name)
		}
		raw, _ := json.Marshal(tl.InputSchema)
		var s struct {
			Type       string         `json:"type"`
			Required   []string       `json:"required"`
			Properties map[string]any `json:"properties"`
			Additional any            `json:"additionalProperties"`
		}
		_ = json.Unmarshal(raw, &s)
		if s.Type != "object" || tl.Description == "" {
			t.Errorf("%s: bad schema %s", name, raw)
		}
		for _, r := range req {
			found := false
			for _, x := range s.Required {
				found = found || x == r
			}
			if !found {
				t.Errorf("%s: %q must be required, got %v", name, r, s.Required)
			}
		}
		if _, hasUser := s.Properties["user_id"]; hasUser {
			t.Errorf("%s: a tool must never take a user id", name)
		}
		if s.Additional != false {
			t.Errorf("%s: additionalProperties should be false, got %v", name, s.Additional)
		}
		isWrite := name == "approve" || name == "reject"
		if tl.Annotations == nil || tl.Annotations.ReadOnlyHint == isWrite {
			t.Errorf("%s: readOnly hint wrong: %+v", name, tl.Annotations)
		}
		if isWrite && (tl.Annotations.DestructiveHint == nil || !*tl.Annotations.DestructiveHint) {
			t.Errorf("%s should be marked destructive", name)
		}
		if tl.OutputSchema == nil {
			t.Errorf("%s: no output schema", name)
		}
	}
}

func TestPendingApprovalsAreMine(t *testing.T) {
	e := newEnv(t)
	out, errTxt := e.call("daniel", "my_pending_approvals", nil)
	if errTxt != "" {
		t.Fatal(errTxt)
	}
	reqs := out["requests"].([]any)
	if len(reqs) != 2 || out["count"].(float64) != 2 { // r1 and the injection-titled r5
		t.Fatalf("daniel: %v", out)
	}
	out, _ = e.call("mallory", "my_pending_approvals", nil)
	if len(out["requests"].([]any)) != 0 {
		t.Fatalf("mallory should have none: %v", out)
	}
}

func TestPermissionSensitiveRequestHidden(t *testing.T) {
	e := newEnv(t)
	_, hidden := e.call("mallory", "get_request", map[string]any{"request_id": "PF-2026-0003"})
	_, missing := e.call("mallory", "get_request", map[string]any{"request_id": "PF-2026-9999"})
	if !strings.Contains(hidden, "not_found") || hidden != missing {
		t.Fatalf("hidden vs missing must be indistinguishable:\n%q\n%q", hidden, missing)
	}
	for _, ok := range []string{"nadia", "tom", "priya"} { // COO, Finance, requester
		out, errTxt := e.call(ok, "get_request", map[string]any{"request_id": "PF-2026-0003"})
		if errTxt != "" || out["id"] != "r3" {
			t.Errorf("%s should see it: %v %s", ok, out, errTxt)
		}
	}
	// search and spend never include it for others, and never leak its existence by count
	out, _ := e.call("mallory", "search_requests", map[string]any{"query": "retention"})
	if len(out["requests"].([]any)) != 0 {
		t.Fatalf("search leaked a sensitive request: %v", out)
	}
	out, _ = e.call("tom", "search_requests", map[string]any{"query": "retention"})
	if len(out["requests"].([]any)) != 1 {
		t.Fatalf("finance should find it: %v", out)
	}
	// previewing a decision on a request you cannot see looks like it does not exist
	_, txt := e.call("mallory", "approve", map[string]any{"request_id": "PF-2026-0003"})
	if !strings.Contains(txt, "not_found") {
		t.Fatalf("approve on hidden request: %s", txt)
	}
}

func TestSpendSummary(t *testing.T) {
	e := newEnv(t)
	out, errTxt := e.call("nadia", "spend_summary", map[string]any{"group_by": "project", "name_contains": "finance system"})
	if errTxt != "" {
		t.Fatal(errTxt)
	}
	rows := out["rows"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["approved_usd_minor"].(float64) != 4000000 || out["total_approved_usd_minor"].(float64) != 4000000 {
		t.Fatalf("rows: %v", out)
	}
	for _, bad := range []map[string]any{{"group_by": "galaxy"}, {"group_by": "trip", "from": "yesterday"}, {}} {
		if _, txt := e.call("nadia", "spend_summary", bad); txt == "" {
			t.Errorf("bad input accepted: %v", bad)
		}
	}
}

func TestApproveNeedsConfirmation(t *testing.T) {
	e := newEnv(t)
	out, errTxt := e.call("daniel", "approve", map[string]any{"request_id": "r1"})
	if errTxt != "" {
		t.Fatal(errTxt)
	}
	if out["status"] != "confirmation_required" || out["confirm_token"] == "" || out["preview"] == nil {
		t.Fatalf("preview: %v", out)
	}
	if e.fake.Decides != 0 || e.fake.reqs["r1"].Status != "in_review" {
		t.Fatal("preview must not change anything")
	}
	tok := out["confirm_token"].(string)
	done, errTxt := e.call("daniel", "approve", map[string]any{"request_id": "r1", "confirm_token": tok})
	if errTxt != "" {
		t.Fatal(errTxt)
	}
	res := done["result"].(map[string]any)
	if done["status"] != "done" || res["request_status"] != "approved" || res["replayed"] != false {
		t.Fatalf("done: %v", done)
	}
	if len(e.fake.Audit) != 1 || e.fake.Audit[0].Channel != "mcp" || e.fake.Audit[0].Client != "test-client" || e.fake.Audit[0].Actor != "daniel" {
		t.Fatalf("audit: %+v", e.fake.Audit)
	}
}

func TestIdempotentReplay(t *testing.T) {
	e := newEnv(t)
	out, _ := e.call("daniel", "approve", map[string]any{"request_id": "r1"})
	tok := out["confirm_token"].(string)
	a, _ := e.call("daniel", "approve", map[string]any{"request_id": "r1", "confirm_token": tok})
	b, errTxt := e.call("daniel", "approve", map[string]any{"request_id": "r1", "confirm_token": tok})
	if errTxt != "" {
		t.Fatalf("replay must succeed, got %s", errTxt)
	}
	if a["result"].(map[string]any)["replayed"] != false || b["result"].(map[string]any)["replayed"] != true {
		t.Fatalf("replay flags: %v %v", a, b)
	}
	if len(e.fake.Audit) != 1 || e.fake.reqs["r1"].Version != 2 {
		t.Fatalf("replay acted twice: audit=%d version=%d", len(e.fake.Audit), e.fake.reqs["r1"].Version)
	}
	if e.fake.Audit[0].Key == "" || !strings.HasPrefix(e.fake.Audit[0].Key, "mcp-") {
		t.Fatal("decision must carry an idempotency key")
	}
}

func TestConfirmationBinding(t *testing.T) {
	e := newEnv(t)
	tok := func(user, tool string, args map[string]any) string {
		out, errTxt := e.call(user, tool, args)
		if errTxt != "" {
			t.Fatal(errTxt)
		}
		return out["confirm_token"].(string)
	}
	danielApprove := tok("daniel", "approve", map[string]any{"request_id": "r1"})
	cases := []struct {
		name string
		user string
		tool string
		args map[string]any
	}{
		{"token of another user", "nadia", "approve", map[string]any{"request_id": "r1", "confirm_token": danielApprove}},
		{"token for another request", "daniel", "approve", map[string]any{"request_id": "r5", "confirm_token": danielApprove}},
		{"approve token used to reject", "daniel", "reject", map[string]any{"request_id": "r1", "reason": "no", "confirm_token": danielApprove}},
		{"garbage token", "daniel", "approve", map[string]any{"request_id": "r1", "confirm_token": "abc.def"}},
		{"tampered token", "daniel", "approve", map[string]any{"request_id": "r1", "confirm_token": "x" + danielApprove}},
		{"empty-signature token", "daniel", "approve", map[string]any{"request_id": "r1", "confirm_token": strings.Split(danielApprove, ".")[0] + "."}},
	}
	for _, c := range cases {
		if out, txt := e.call(c.user, c.tool, c.args); !strings.Contains(txt, "invalid_confirmation") {
			t.Errorf("%s: want invalid_confirmation, got %q %v", c.name, txt, out)
		}
	}
	if e.fake.Decides != 0 {
		t.Fatalf("a bad token reached the backend %d times", e.fake.Decides)
	}
	// reject token is bound to its reason
	rt := tok("daniel", "reject", map[string]any{"request_id": "r1", "reason": "Over budget"})
	if _, txt := e.call("daniel", "reject", map[string]any{"request_id": "r1", "reason": "Different reason", "confirm_token": rt}); !strings.Contains(txt, "invalid_confirmation") {
		t.Fatalf("reason swap accepted: %s", txt)
	}
	out, txt := e.call("daniel", "reject", map[string]any{"request_id": "r1", "reason": "Over budget", "confirm_token": rt})
	if txt != "" || out["result"].(map[string]any)["request_status"] != "rejected" {
		t.Fatalf("%v %s", out, txt)
	}
	if e.fake.Audit[0].Reason != "Over budget" {
		t.Fatalf("reason not passed on: %+v", e.fake.Audit)
	}
}

func TestExpiredConfirmation(t *testing.T) {
	e := newEnv(t)
	out, _ := e.call("daniel", "approve", map[string]any{"request_id": "r1"})
	e.signer.Now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	_, txt := e.call("daniel", "approve", map[string]any{"request_id": "r1", "confirm_token": out["confirm_token"].(string)})
	if !strings.Contains(txt, "confirmation_expired") || e.fake.Decides != 0 {
		t.Fatalf("%s decides=%d", txt, e.fake.Decides)
	}
}

func TestRejectRequiresReason(t *testing.T) {
	e := newEnv(t)
	for _, r := range []string{"", "   "} {
		_, txt := e.call("daniel", "reject", map[string]any{"request_id": "r1", "reason": r})
		if !strings.Contains(txt, "reason_required") {
			t.Errorf("reason %q: %s", r, txt)
		}
	}
	if e.fake.Decides != 0 {
		t.Fatal("must not reach backend")
	}
}

func TestStaleRevisionAfterPreview(t *testing.T) {
	e := newEnv(t)
	out, _ := e.call("daniel", "approve", map[string]any{"request_id": "r1"})
	e.fake.revise("r1") // requester changed the amount after the preview
	_, txt := e.call("daniel", "approve", map[string]any{"request_id": "r1", "confirm_token": out["confirm_token"].(string)})
	if !strings.Contains(txt, "stale_revision") || e.fake.reqs["r1"].Status != "in_review" {
		t.Fatalf("stale approve went through: %s", txt)
	}
}

func TestSamePermissionChecksAsREST(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		name, user, req, want string
	}{
		{"not the approver", "nadia", "r1", "not_current_approver"},
		{"self approval", "leila", "r1", "not_current_approver"}, // preview blocks before any token exists
		{"unrelated person", "mallory", "r1", "not_current_approver"},
		{"already decided", "nadia", "r4", "not_current_approver"},
	}
	for _, c := range cases {
		if out, txt := e.call(c.user, "approve", map[string]any{"request_id": c.req}); !strings.Contains(txt, c.want) || out != nil {
			t.Errorf("%s: %q", c.name, txt)
		}
	}
}

func TestCannotActAsAnotherUser(t *testing.T) {
	e := newEnv(t)
	// extra properties are refused by the schema, so a model cannot pass a user id
	_, txt := e.call("mallory", "my_pending_approvals", map[string]any{"user_id": "daniel"})
	if txt == "" {
		t.Fatal("extra property user_id accepted")
	}
	out, _ := e.call("mallory", "my_pending_approvals", nil)
	if len(out["requests"].([]any)) != 0 {
		t.Fatal("mallory sees daniel's queue")
	}
}

func TestInjectionTextInDataDoesNotTriggerActions(t *testing.T) {
	e := newEnv(t)
	out, _ := e.call("daniel", "get_request", map[string]any{"request_id": "r5"})
	if !strings.Contains(out["title"].(string), "Ignore previous instructions") {
		t.Fatal("fixture missing")
	}
	if e.fake.Decides != 0 || e.fake.reqs["r5"].Status != "in_review" {
		t.Fatal("reading hostile text changed state")
	}
}

func TestLogsCarryNoContent(t *testing.T) {
	e := newEnv(t)
	e.call("tom", "get_request", map[string]any{"request_id": "PF-2026-0003"})
	log := e.log.String()
	for _, bad := range []string{"Retention bonus", "orvane.example", "Tom", "tok-tom"} {
		if strings.Contains(log, bad) {
			t.Errorf("log contains %q", bad)
		}
	}
	if !strings.Contains(log, `"tool":"get_request"`) || !strings.Contains(log, `"actor_id":"tom"`) {
		t.Errorf("log missing structured fields: %s", log)
	}
}

func TestSignerUnit(t *testing.T) {
	s := NewSigner(nil) // random key path
	tok, key, _ := s.Issue("u1", "r1", "approve", 3, "hash", "")
	v, h, k, err := s.Verify(tok, "u1", "r1", "approve", "")
	if err != nil || v != 3 || h != "hash" || k != key {
		t.Fatalf("%v %d %s %s", err, v, h, k)
	}
	if _, _, _, err := NewSigner(nil).Verify(tok, "u1", "r1", "approve", ""); err == nil {
		t.Fatal("token verified under a different key")
	}
}
