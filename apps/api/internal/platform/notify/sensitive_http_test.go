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
	require.Equal(t, "A sensitive request needs your approval", mail.sent[0].Subject)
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
		require.Equal(t, "A sensitive request needs your approval", s)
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
