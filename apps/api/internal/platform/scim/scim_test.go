package scim_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/notify"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/offboard"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/outbox"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/scim"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
)

func TestMain(m *testing.M) {
	c := m.Run()
	dbtest.Terminate()
	os.Exit(c)
}

const token = "scim-secret-token"

type revoker struct {
	mu  sync.Mutex
	ids []string
}

func (r *revoker) RevokeAll(_ context.Context, id string) error {
	r.mu.Lock()
	r.ids = append(r.ids, id)
	r.mu.Unlock()
	return nil
}

type h struct {
	t    *testing.T
	app  *fiber.App
	org  testkit.Org
	pool *pgxpool.Pool
	aud  *testkit.RecAudit
	rev  *revoker
	srv  *scim.Server
}

func setup(t *testing.T) *h {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	aud := &testkit.RecAudit{}
	rev := &revoker{}
	ev := outbox.Writer{}
	srv := &scim.Server{Pool: pool, Token: token, BaseURL: "https://preflight.example/scim/v2", Events: ev, Audit: aud,
		Offboard: &offboard.Offboarder{Pool: pool, Events: ev, Audit: aud, Sessions: rev}}
	app := fiber.New()
	srv.Routes(app)
	hh := &h{t: t, app: app, org: org, aud: aud, rev: rev, srv: srv}
	hh.pool = pool
	return hh
}

func (h *h) do(method, path string, body any, auth ...string) (int, map[string]any, http.Header) {
	h.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/scim+json")
	tk := token
	if len(auth) > 0 {
		tk = auth[0]
	}
	if tk != "-" {
		req.Header.Set("Authorization", "Bearer "+tk)
	}
	resp, err := h.app.Test(req, fiber.TestConfig{Timeout: 20 * time.Second})
	require.NoError(h.t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	if len(raw) > 0 {
		require.NoError(h.t, json.Unmarshal(raw, &out), string(raw))
	}
	return resp.StatusCode, out, resp.Header
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }

// RFC 7643 section 8.1 (minimal representation of a User), with our enterprise manager reference filled in.
func rfcUser(managerID string) map[string]any {
	u := map[string]any{
		"schemas":     []string{"urn:ietf:params:scim:schemas:core:2.0:User", "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"},
		"externalId":  "701984",
		"userName":    "bjensen@example.com",
		"name":        map[string]any{"formatted": "Ms. Barbara J Jensen, III", "familyName": "Jensen", "givenName": "Barbara"},
		"displayName": "Babs Jensen",
		"title":       "Tour Guide",
		"emails": []map[string]any{
			{"value": "bjensen@example.com", "type": "work", "primary": true},
			{"value": "babs@jensen.org", "type": "home"},
		},
		"preferredLanguage": "en-US",
		"active":            true,
		"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User": map[string]any{
			"employeeNumber": "701984", "department": "Tour Operations",
			"manager": map[string]any{"value": managerID, "displayName": "John Smith"},
		},
	}
	return u
}

func TestAuth(t *testing.T) {
	h := setup(t)
	code, body, _ := h.do("GET", "/scim/v2/Users", nil, "-")
	require.Equal(t, 401, code)
	require.Equal(t, "401", body["status"])
	require.Contains(t, body["schemas"], "urn:ietf:params:scim:api:messages:2.0:Error")
	code, _, _ = h.do("GET", "/scim/v2/Users", nil, "wrong")
	require.Equal(t, 401, code)
	h.srv.Token = ""
	code, _, _ = h.do("GET", "/scim/v2/Users", nil)
	require.Equal(t, 503, code, "SCIM disabled when no token is configured")
}

func TestDiscoveryEndpoints(t *testing.T) {
	h := setup(t)
	code, spc, _ := h.do("GET", "/scim/v2/ServiceProviderConfig", nil)
	require.Equal(t, 200, code)
	require.Equal(t, true, spc["patch"].(map[string]any)["supported"])
	require.Equal(t, false, spc["bulk"].(map[string]any)["supported"])
	require.Equal(t, true, spc["filter"].(map[string]any)["supported"])
	require.Equal(t, "oauthbearertoken", spc["authenticationSchemes"].([]any)[0].(map[string]any)["type"])

	_, schemas, _ := h.do("GET", "/scim/v2/Schemas", nil)
	var ids []string
	for _, s := range schemas["Resources"].([]any) {
		ids = append(ids, str(s.(map[string]any), "id"))
	}
	require.Contains(t, ids, "urn:ietf:params:scim:schemas:core:2.0:User")
	require.Contains(t, ids, "urn:ietf:params:scim:schemas:core:2.0:Group")
	require.Contains(t, ids, "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User")
	code, one, _ := h.do("GET", "/scim/v2/Schemas/urn:ietf:params:scim:schemas:core:2.0:User", nil)
	require.Equal(t, 200, code)
	require.Equal(t, "User", one["name"])
	code, _, _ = h.do("GET", "/scim/v2/Schemas/nope", nil)
	require.Equal(t, 404, code)

	_, rts, _ := h.do("GET", "/scim/v2/ResourceTypes", nil)
	require.EqualValues(t, 2, rts["totalResults"])
	code, rt, _ := h.do("GET", "/scim/v2/ResourceTypes/User", nil)
	require.Equal(t, 200, code)
	require.Equal(t, "/Users", rt["endpoint"])
}

func TestJoinerFromRFC7643Example(t *testing.T) {
	h := setup(t)
	code, u, hdr := h.do("POST", "/scim/v2/Users", rfcUser(h.org.Nadia))
	require.Equal(t, 201, code, u)
	id := str(u, "id")
	require.NotEmpty(t, id)
	require.Equal(t, "https://preflight.example/scim/v2/Users/"+id, hdr.Get("Location"))
	require.Equal(t, "bjensen@example.com", u["userName"])
	require.Equal(t, "Babs Jensen", u["displayName"])
	require.Equal(t, "701984", u["externalId"])
	require.Equal(t, "Babs", u["name"].(map[string]any)["givenName"], "name parts are derived from displayName: Preflight stores one display name")
	ent := u["urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"].(map[string]any)
	require.Equal(t, h.org.Nadia, ent["manager"].(map[string]any)["value"], "manager from the enterprise extension")
	require.Equal(t, "Tour Operations", ent["department"], "unknown department is created")
	require.Equal(t, "User", u["meta"].(map[string]any)["resourceType"])
	require.Equal(t, 1, testkit.Count(t, h.pool, `SELECT count(*) FROM departments WHERE name='Tour Operations'`))
	require.Contains(t, testkit.OutboxTypes(t, h.pool), cloudevent.UserProvisioned)
	require.Contains(t, h.aud.Actions(), "user.provisioned")
}

func TestUpsertByExternalIDAndEmailAdoption(t *testing.T) {
	h := setup(t)
	_, first, _ := h.do("POST", "/scim/v2/Users", rfcUser(h.org.Nadia))
	again := rfcUser(h.org.Nadia)
	again["title"] = "Senior Tour Guide"
	code, second, _ := h.do("POST", "/scim/v2/Users", again)
	require.Equal(t, 200, code, "second POST with the same externalId updates")
	require.Equal(t, str(first, "id"), str(second, "id"))
	require.Equal(t, "Senior Tour Guide", second["title"])
	require.Equal(t, 1, testkit.Count(t, h.pool, `SELECT count(*) FROM users WHERE email='bjensen@example.com'`))

	// a seeded person (no externalId yet) is adopted by email on first sync
	code, adopted, _ := h.do("POST", "/scim/v2/Users", map[string]any{"externalId": "ext-leila", "userName": "leila.kabila@orvane.example", "displayName": "Leila Kabila"})
	require.Equal(t, 200, code)
	require.Equal(t, h.org.Leila, str(adopted, "id"))
	require.Equal(t, "ext-leila", str(adopted, "externalId"))

	// the same email under a different externalId is a conflict
	code, conflict, _ := h.do("POST", "/scim/v2/Users", map[string]any{"externalId": "someone-else", "userName": "leila.kabila@orvane.example"})
	require.Equal(t, 409, code)
	require.Equal(t, "uniqueness", conflict["scimType"])
}

func TestFilterEqUserNameAndExternalID(t *testing.T) {
	h := setup(t)
	h.do("POST", "/scim/v2/Users", rfcUser(h.org.Nadia))
	code, l, _ := h.do("GET", `/scim/v2/Users?filter=userName%20eq%20%22BJensen%40example.com%22`, nil)
	require.Equal(t, 200, code)
	require.EqualValues(t, 1, l["totalResults"], "userName match is case-insensitive")
	require.Equal(t, "urn:ietf:params:scim:api:messages:2.0:ListResponse", l["schemas"].([]any)[0])
	code, l, _ = h.do("GET", `/scim/v2/Users?filter=externalId%20eq%20%22701984%22`, nil)
	require.Equal(t, 200, code)
	require.EqualValues(t, 1, l["totalResults"])
	_, l, _ = h.do("GET", `/scim/v2/Users?filter=externalId%20eq%20%22nobody%22`, nil)
	require.EqualValues(t, 0, l["totalResults"])
	code, e, _ := h.do("GET", `/scim/v2/Users?filter=title%20co%20%22x%22`, nil)
	require.Equal(t, 400, code)
	require.Equal(t, "invalidFilter", e["scimType"])
	_, all, _ := h.do("GET", "/scim/v2/Users?count=2&startIndex=1", nil)
	require.EqualValues(t, 2, all["itemsPerPage"])
	require.Greater(t, all["totalResults"].(float64), float64(2))
}

func TestPatchOperations(t *testing.T) {
	h := setup(t)
	_, u, _ := h.do("POST", "/scim/v2/Users", rfcUser(h.org.Nadia))
	id := str(u, "id")
	patch := func(ops ...map[string]any) (int, map[string]any) {
		code, body, _ := h.do("PATCH", "/scim/v2/Users/"+id, map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:PatchOp"}, "Operations": ops})
		return code, body
	}
	// RFC 7644 3.5.2.3: replace with path
	code, b := patch(map[string]any{"op": "replace", "path": "title", "value": "Tour Lead"})
	require.Equal(t, 200, code, b)
	require.Equal(t, "Tour Lead", b["title"])
	// nested sub-attribute path
	_, b = patch(map[string]any{"op": "replace", "path": "name.givenName", "value": "Barb"})
	require.Equal(t, "Barb Jensen", b["displayName"])
	// valuePath filter on emails (RFC 7644 3.5.2.3 example shape)
	_, b = patch(map[string]any{"op": "replace", "path": `emails[type eq "work"].value`, "value": "barb.jensen@example.com"})
	require.Equal(t, "barb.jensen@example.com", b["userName"])
	// no-path form with an object value (Entra ID style) including a string boolean
	_, b = patch(map[string]any{"op": "Replace", "value": map[string]any{"title": "Guide", "preferredLanguage": "fr"}})
	require.Equal(t, "Guide", b["title"])
	require.Equal(t, "fr", b["preferredLanguage"])
	// enterprise extension by URN path
	_, b = patch(map[string]any{"op": "replace", "path": "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:manager", "value": map[string]any{"value": h.org.Tom}})
	require.Equal(t, h.org.Tom, b["urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"].(map[string]any)["manager"].(map[string]any)["value"])
	// remove manager
	_, b = patch(map[string]any{"op": "remove", "path": "manager"})
	_, has := b["urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"].(map[string]any)["manager"]
	require.False(t, has)
	// roles add / remove with filter
	_, b = patch(map[string]any{"op": "add", "path": "roles", "value": []map[string]any{{"value": "manager"}}})
	require.Len(t, b["roles"], 1)
	_, b = patch(map[string]any{"op": "remove", "path": `roles[value eq "manager"]`})
	require.Len(t, b["roles"], 0)
	// errors
	code, e := patch(map[string]any{"op": "add", "path": "roles", "value": []map[string]any{{"value": "emperor"}}})
	require.Equal(t, 400, code)
	require.Equal(t, "invalidValue", e["scimType"])
	code, e = patch(map[string]any{"op": "replace", "path": "nonsense", "value": "x"})
	require.Equal(t, 400, code)
	require.Equal(t, "invalidPath", e["scimType"])
	code, _, _ = h.do("PATCH", "/scim/v2/Users/00000000-0000-0000-0000-000000000000", map[string]any{"Operations": []map[string]any{{"op": "replace", "path": "title", "value": "x"}}})
	require.Equal(t, 404, code)
	code, _ = patch()
	require.Equal(t, 400, code)
}

func TestPutReplacesOptionalAttributes(t *testing.T) {
	h := setup(t)
	_, u, _ := h.do("POST", "/scim/v2/Users", rfcUser(h.org.Nadia))
	id := str(u, "id")
	code, b, _ := h.do("PUT", "/scim/v2/Users/"+id, map[string]any{"userName": "bjensen@example.com", "externalId": "701984", "displayName": "Babs Jensen"})
	require.Equal(t, 200, code, b)
	require.Equal(t, "", b["title"], "omitted optional attribute is cleared")
	_, hasEnt := b["urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"]
	require.False(t, hasEnt, "manager and department cleared")
}

func TestLeaverHandsPendingApprovalsToManager(t *testing.T) {
	h := setup(t)
	p, org := h.pool, h.org
	// Leila's request waits on Mia (line manager); Mia's own open request is owned by Mia.
	r1 := testkit.NewRequest(t, p, org, org.Leila, org.CatIT, "in_review", 250000, "USD", 1, false)
	s1 := testkit.AddStep(t, p, r1, 1, "line_manager", org.Mia, "pending", time.Now())
	s2 := testkit.AddStep(t, p, r1, 2, "it", org.Daniel, "waiting", time.Time{})
	// a request raised by Priya (Mia's manager) that Mia is asked to approve: must not go back to Priya
	r2 := testkit.NewRequest(t, p, org, org.Priya, org.CatIT, "in_review", 90000, "USD", 1, false)
	s3 := testkit.AddStep(t, p, r2, 1, "line_manager", org.Mia, "pending", time.Now())
	r3 := testkit.NewRequest(t, p, org, org.Mia, org.CatIT, "in_review", 5000, "USD", 1, false)
	testkit.AddStep(t, p, r3, 1, "line_manager", org.Priya, "pending", time.Now())
	testkit.Exec(t, p, `INSERT INTO delegations (delegator_id, delegate_id, starts_at, ends_at, created_by) VALUES ($1,$2,now()-interval '1 day', now()+interval '3 days', $1)`, org.Mia, org.Omar)
	testkit.Exec(t, p, `UPDATE users SET external_id='ext-mia' WHERE id=$1`, org.Mia)

	code, body, _ := h.do("PATCH", "/scim/v2/Users/"+org.Mia, map[string]any{"Operations": []map[string]any{{"op": "replace", "path": "active", "value": "False"}}})
	require.Equal(t, 200, code, body)
	require.Equal(t, false, body["active"])

	approver := func(step string) string {
		var a string
		require.NoError(t, p.QueryRow(context.Background(), `SELECT approver_id::text FROM approval_steps WHERE id=$1`, step).Scan(&a))
		return a
	}
	require.Equal(t, org.Priya, approver(s1), "pending approval moves to the leaver's manager")
	require.Equal(t, org.Daniel, approver(s2), "other approvers are untouched")
	require.Equal(t, org.Nadia, approver(s3), "never to the requester: next up the chain")
	var owner string
	require.NoError(t, p.QueryRow(context.Background(), `SELECT owner_id::text FROM requests WHERE id=$1`, r3.ID).Scan(&owner))
	require.Equal(t, org.Priya, owner, "the leaver's open request gets an owner")
	var requester string
	require.NoError(t, p.QueryRow(context.Background(), `SELECT requester_id::text FROM requests WHERE id=$1`, r3.ID).Scan(&requester))
	require.Equal(t, org.Mia, requester, "the requester of record does not change")
	var mgr string
	require.NoError(t, p.QueryRow(context.Background(), `SELECT manager_id::text FROM users WHERE id=$1`, org.Leila).Scan(&mgr))
	require.Equal(t, org.Priya, mgr, "reports move up")
	require.Equal(t, 1, testkit.Count(t, p, `SELECT count(*) FROM users WHERE id=$1 AND NOT active AND deprovisioned_at IS NOT NULL`, org.Mia))
	require.Equal(t, 1, testkit.Count(t, p, `SELECT count(*) FROM delegations WHERE delegator_id=$1 AND revoked_at IS NOT NULL`, org.Mia), "delegations end")
	require.Equal(t, []string{org.Mia}, h.rev.ids, "sessions revoked")
	require.Equal(t, 2, countAction(h.aud, "approval.handed_over"))
	require.Equal(t, 1, countAction(h.aud, "request.owner_changed"))
	require.Equal(t, 1, countAction(h.aud, "approval.moved_off_owner"), "the owner of the leaver's own request is not also its approver")
	require.Equal(t, 1, countAction(h.aud, "user.deprovisioned"))
	require.Contains(t, testkit.OutboxTypes(t, p), cloudevent.UserDeprovisioned)
	require.Equal(t, 1, testkit.Count(t, p, `SELECT count(*) FROM scim_log WHERE operation='PATCH' AND result='deprovisioned'`))

	// replay of the same deactivation changes nothing
	code, _, _ = h.do("PATCH", "/scim/v2/Users/"+org.Mia, map[string]any{"Operations": []map[string]any{{"op": "replace", "path": "active", "value": false}}})
	require.Equal(t, 200, code)
	require.Equal(t, 2, countAction(h.aud, "approval.handed_over"))

	// the new approver is told, by the notifier, from that very event
	mail := &capMailer{}
	n := notify.New(notify.Notifier{Pool: p, Mailer: mail, Teams: noTeams{}, Cfg: notify.Config{PublicURL: "https://preflight.example"}})
	in := bus.NewInline(bus.Options{Seen: bus.PGSeen{Pool: p}})
	in.Register(bus.Consumer{Name: "notifier", Types: notify.EventTypes, Handle: n.Handle})
	_, err := (&outbox.Relay{Pool: p, Pub: in}).Drain(context.Background())
	require.NoError(t, err)
	var priyaMsg, nadiaMsg string
	for _, m := range mail.sent {
		if m.To == "priya.nair@orvane.example" && strings.Contains(m.Subject, "handed to you") {
			priyaMsg = m.Text
		}
		if m.To == "nadia.frost@orvane.example" && strings.Contains(m.Subject, "handed to you") {
			nadiaMsg = m.Text
		}
	}
	require.Contains(t, priyaMsg, "Mia Fontaine has left")
	require.Contains(t, priyaMsg, r1.Number)
	require.Contains(t, nadiaMsg, r2.Number)
}

func countAction(a *testkit.RecAudit, action string) int {
	n := 0
	for _, x := range a.Actions() {
		if x == action {
			n++
		}
	}
	return n
}

type capMailer struct {
	mu   sync.Mutex
	sent []notify.Mail
}

func (c *capMailer) Send(_ context.Context, m notify.Mail) error {
	c.mu.Lock()
	c.sent = append(c.sent, m)
	c.mu.Unlock()
	return nil
}

type noTeams struct{}

func (noTeams) Post(context.Context, string, map[string]any) error { return nil }

func TestDeleteDeprovisionsAndReactivationWorks(t *testing.T) {
	h := setup(t)
	_, u, _ := h.do("POST", "/scim/v2/Users", rfcUser(h.org.Nadia))
	id := str(u, "id")
	code, _, _ := h.do("DELETE", "/scim/v2/Users/"+id, nil)
	require.Equal(t, 204, code)
	_, b, _ := h.do("GET", "/scim/v2/Users/"+id, nil)
	require.Equal(t, false, b["active"], "never hard-deleted: the audit trail needs the account")
	code, b, _ = h.do("PATCH", "/scim/v2/Users/"+id, map[string]any{"Operations": []map[string]any{{"op": "replace", "path": "active", "value": true}}})
	require.Equal(t, 200, code)
	require.Equal(t, true, b["active"])
	require.Contains(t, h.aud.Actions(), "user.reactivated")
}

func TestLastApproverCannotLeaveWithoutSuccessor(t *testing.T) {
	h := setup(t)
	// Nadia is the COO with no manager and there is no other COO
	code, e, _ := h.do("PATCH", "/scim/v2/Users/"+h.org.Nadia, map[string]any{"Operations": []map[string]any{{"op": "replace", "path": "active", "value": false}}})
	require.Equal(t, 409, code, e)
	require.Equal(t, 1, testkit.Count(t, h.pool, `SELECT count(*) FROM users WHERE id=$1 AND active`, h.org.Nadia), "rolled back: still active")
}

func TestGroupsAreDepartments(t *testing.T) {
	h := setup(t)
	code, g, _ := h.do("POST", "/scim/v2/Groups", map[string]any{"displayName": "Treasury", "externalId": "TREASURY", "members": []map[string]any{{"value": h.org.Sofia}}})
	require.Equal(t, 201, code, g)
	gid := str(g, "id")
	require.Len(t, g["members"], 1)
	// RFC 7644 3.5.2.1 add members, then 3.5.2.2 remove by filter
	code, g, _ = h.do("PATCH", "/scim/v2/Groups/"+gid, map[string]any{"Operations": []map[string]any{{"op": "add", "path": "members", "value": []map[string]any{{"value": h.org.Leila}}}}})
	require.Equal(t, 200, code, g)
	require.Len(t, g["members"], 2)
	_, u, _ := h.do("GET", "/scim/v2/Users/"+h.org.Leila, nil)
	require.Equal(t, "Treasury", u["urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"].(map[string]any)["department"])
	code, g, _ = h.do("PATCH", "/scim/v2/Groups/"+gid, map[string]any{"Operations": []map[string]any{{"op": "remove", "path": `members[value eq "` + h.org.Leila + `"]`}}})
	require.Equal(t, 200, code, g)
	require.Len(t, g["members"], 1)
	_, l, _ := h.do("GET", `/scim/v2/Groups?filter=displayName%20eq%20%22treasury%22`, nil)
	require.EqualValues(t, 1, l["totalResults"])
	code, _, _ = h.do("PATCH", "/scim/v2/Groups/"+gid, map[string]any{"Operations": []map[string]any{{"op": "replace", "path": "displayName", "value": "Group Treasury"}}})
	require.Equal(t, 200, code)
	code, _, _ = h.do("DELETE", "/scim/v2/Groups/"+gid, nil)
	require.Equal(t, 204, code)
	code, _, _ = h.do("GET", "/scim/v2/Groups/"+gid, nil)
	require.Equal(t, 404, code)
	code, e, _ := h.do("POST", "/scim/v2/Groups", map[string]any{"members": []any{}})
	require.Equal(t, 400, code)
	require.Equal(t, "invalidValue", e["scimType"])
}
