package notify_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/notify"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/visibility"
)

func httpFor(pool *pgxpool.Pool, n *notify.Notifier, audit ports.Auditor) *fiber.App {
	app := fiber.New()
	h := &notify.HTTP{N: n, Vis: &visibility.Checker{Pool: pool}, Audit: audit,
		Auth:  func(c fiber.Ctx) (ports.Actor, bool) { u := c.Get("X-User"); return ports.Actor{ID: u}, u != "" },
		Admin: func(c fiber.Ctx) error { return c.Next() }}
	h.Routes(app.Group("/api/v1"))
	return app
}

func call(t *testing.T, app *fiber.App, method, path, user, body string) (int, string) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-User", user)
	resp, err := app.Test(r, fiber.TestConfig{Timeout: 20 * time.Second})
	require.NoError(t, err)
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestSensitiveRequestSubjectsCarryNoNumberOrAmount(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	mail := &fakeMailer{}
	n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 123456700, "USD", 1, true)
	step := testkit.AddStep(t, pool, req, 1, "it", org.Daniel, "pending", time.Now())
	require.NoError(t, n.Handle(context.Background(), stepEvent(t, cloudevent.StepActivated, req, step, org.Daniel, nil)))

	require.Len(t, mail.sent, 1)
	require.Equal(t, "A request needs your approval", mail.sent[0].Subject)
	var subjects []string
	rows, err := pool.Query(context.Background(), `SELECT subject FROM notifications`)
	require.NoError(t, err)
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		subjects = append(subjects, s)
	}
	rows.Close()
	require.NotEmpty(t, subjects)
	for _, s := range subjects {
		require.NotContains(t, s, req.Number)
		require.NotContains(t, s, "1,234,567")
		require.NotContains(t, s, "Starlink", "no title either")
		require.Equal(t, "A request needs your approval", s)
	}

	// an ordinary request keeps its informative subject
	open := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100000, "USD", 1, false)
	step2 := testkit.AddStep(t, pool, open, 1, "it", org.Daniel, "pending", time.Now())
	require.NoError(t, n.Handle(context.Background(), stepEvent(t, cloudevent.StepActivated, open, step2, org.Daniel, nil)))
	require.Contains(t, mail.sent[len(mail.sent)-1].Subject, open.Number)
}

func TestAdminNotificationViewAppliesTheRequestVisibilityRules(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	n := notify.New(notify.Notifier{Pool: pool, Mailer: &fakeMailer{}, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	sens := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 123456700, "USD", 1, true)
	sStep := testkit.AddStep(t, pool, sens, 1, "it", org.Daniel, "pending", time.Now())
	open := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100000, "USD", 1, false)
	oStep := testkit.AddStep(t, pool, open, 1, "it", org.Daniel, "pending", time.Now())
	require.NoError(t, n.Handle(context.Background(), stepEvent(t, cloudevent.StepActivated, sens, sStep, org.Daniel, nil)))
	require.NoError(t, n.Handle(context.Background(), stepEvent(t, cloudevent.StepActivated, open, oStep, org.Daniel, nil)))
	app := httpFor(pool, n, nil)

	type row struct {
		RequestID *string `json:"request_id"`
		Subject   string  `json:"subject"`
		Body      string  `json:"body"`
		Payload   any     `json:"payload"`
	}
	list := func(path, user string) []row {
		code, body := call(t, app, "GET", path, user, "")
		require.Equal(t, 200, code, body)
		var out []row
		require.NoError(t, json.Unmarshal([]byte(body), &out))
		return out
	}

	// the administrator cannot read a sensitive request, so the view shows nothing of it: not the number, the amount or the card
	adminRows := list("/api/v1/admin/notifications", org.Karim)
	require.NotEmpty(t, adminRows)
	sawSensitive, sawOpen := false, false
	for _, r := range adminRows {
		switch *r.RequestID {
		case sens.ID:
			sawSensitive = true
			require.Equal(t, notify.HiddenSubject, r.Subject)
			require.Empty(t, r.Body)
			require.Nil(t, r.Payload)
		case open.ID:
			sawOpen = true
			require.Contains(t, r.Subject, open.Number, "an ordinary request stays fully visible to the administrator")
			require.NotEmpty(t, r.Body)
		}
	}
	require.True(t, sawSensitive && sawOpen)
	code, raw := call(t, app, "GET", "/api/v1/admin/notifications", org.Karim, "")
	require.Equal(t, 200, code)
	require.NotContains(t, raw, sens.Number)
	require.NotContains(t, raw, "1,234,567")

	// the approver, who may see it, reads his own copy in full
	mine := list("/api/v1/notifications", org.Daniel)
	found := false
	for _, r := range mine {
		if r.RequestID != nil && *r.RequestID == sens.ID {
			found = true
			require.NotEqual(t, notify.HiddenSubject, r.Subject)
			require.NotEmpty(t, r.Body)
		}
	}
	require.True(t, found)

	// the same rule applies on his own list the moment his access ends (the step now belongs to someone else)
	testkit.Exec(t, pool, `UPDATE approval_steps SET approver_id=$2 WHERE id=$1`, sStep, org.Omar)
	for _, r := range list("/api/v1/notifications", org.Daniel) {
		if r.RequestID != nil && *r.RequestID == sens.ID {
			require.Equal(t, notify.HiddenSubject, r.Subject)
			require.Empty(t, r.Body)
		}
	}
}

func TestChangingNotificationSettingsIsAudited(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	testkit.Exec(t, pool, `INSERT INTO notification_settings (id) VALUES (1) ON CONFLICT DO NOTHING`)
	n := notify.New(notify.Notifier{Pool: pool, Mailer: &fakeMailer{}, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	rec := &testkit.RecAudit{}
	app := httpFor(pool, n, rec)

	code, body := call(t, app, "PUT", "/api/v1/admin/notification-settings", org.Karim, `{"teams_webhook_url":"http://insecure.example/x"}`)
	require.Equal(t, 422, code, body)
	require.Empty(t, rec.Actions(), "a refused change leaves no audit row")

	code, body = call(t, app, "PUT", "/api/v1/admin/notification-settings", org.Karim, `{"teams_webhook_url":"https://hook.example/very-secret-token"}`)
	require.Equal(t, 200, code, body)
	require.Equal(t, []string{"settings.notifications_changed"}, rec.Actions())
	e := rec.Entries[0]
	require.Equal(t, org.Karim, e.ActorID)
	require.Contains(t, e.Summary, "replaced")
	j, _ := json.Marshal(e)
	require.NotContains(t, string(j), "very-secret-token", "the webhook URL is a secret and never enters the audit log")
	require.Equal(t, true, e.Data["teams_webhook_set"])
}

// Someone covering reads a restricted request only inside Preflight, where it is recorded: their message carries none
// of it, and neither the stored message nor live updates open it, during the cover or after.
func TestCoverIsSentNothingOfARestrictedRequest(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	mail := &fakeMailer{}
	n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	testkit.Exec(t, pool, `INSERT INTO delegations (delegator_id, delegate_id, starts_at, ends_at, created_by) VALUES ($1,$2,now() - interval '1 hour',now() + interval '1 day',$1)`, org.Nadia, org.Omar)
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 1234500, "USD", 1, true)
	step := testkit.AddStep(t, pool, req, 1, "coo", org.Nadia, "pending", time.Now())
	require.NoError(t, n.Handle(ctx, stepEvent(t, cloudevent.StepActivated, req, step, org.Nadia, nil)))

	body := func(recipient string) string {
		var s string
		require.NoError(t, pool.QueryRow(ctx, `SELECT string_agg(subject || ' ' || body || ' ' || COALESCE(payload::text,''), ' ') FROM notifications WHERE recipient_id=$1`, recipient).Scan(&s))
		return s
	}
	for _, secret := range []string{"Starlink", "12,345", "Leila"} {
		require.NotContains(t, body(org.Omar), secret, "the cover")
	}
	require.Contains(t, body(org.Nadia), "Starlink", "the approver still gets the detail")

	ok, err := (&visibility.Checker{Pool: pool}).CanSee(ctx, org.Omar, req.ID)
	require.NoError(t, err)
	require.False(t, ok, "no live updates or receipts through cover")
}

// Only a delegate who could decide the step is asked to; and a replaced quote reaches Finance.
func TestBarredDelegateIsNotAskedAndAReplacedQuoteIsTold(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	n := notify.New(notify.Notifier{Pool: pool, Mailer: &fakeMailer{}, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	// Priya covers for Nadia; Leila is in Priya's reporting line
	testkit.Exec(t, pool, `INSERT INTO delegations (delegator_id, delegate_id, starts_at, ends_at, created_by) VALUES ($1,$2,now() - interval '1 hour',now() + interval '1 day',$1)`, org.Nadia, org.Priya)
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 600000, "USD", 1, false)
	step := testkit.AddStep(t, pool, req, 1, "coo", org.Nadia, "pending", time.Now())
	require.NoError(t, n.Handle(ctx, stepEvent(t, cloudevent.StepActivated, req, step, org.Nadia, nil)))
	count := func(recipient, kind string) int {
		var c int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE recipient_id=$1 AND kind=$2`, recipient, kind).Scan(&c))
		return c
	}
	require.NotZero(t, count(org.Nadia, "approval_requested"))
	require.Zero(t, count(org.Priya, "approval_requested"))

	testkit.Exec(t, pool, `UPDATE approval_steps SET status='approved', decided_by=$2, decided_at=now() WHERE id=$1`, step, org.Nadia)
	ev := testkit.Event(t, cloudevent.AmountRevised, req.ID, cloudevent.RevisedPayload{RequestRef: cloudevent.RequestRef{RequestID: req.ID, ActorID: org.Leila}, Classification: "unchanged"})
	require.NoError(t, n.Handle(ctx, ev))
	require.NotZero(t, count(org.Tom, "quote_replaced"), "Finance")
	require.NotZero(t, count(org.Nadia, "quote_replaced"), "the last approver")
}
