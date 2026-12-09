package platform_test

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
)

// Start wires the audit writer and the visibility rule into the admin routes; a handler left unwired would silently
// skip its audit row or show a sensitive request.
func TestStartWiresAuditAndVisibilityIntoAdminRoutes(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	testkit.Exec(t, pool, `INSERT INTO notification_settings (id) VALUES (1) ON CONFLICT DO NOTHING`)
	rec := &testkit.RecAudit{}
	app := fiber.New()
	p, err := platform.Start(context.Background(), platform.Deps{
		Pool: pool, API: app.Group("/api/v1"), Root: app, Audit: rec,
		Auth:   func(c fiber.Ctx) (ports.Actor, bool) { u := c.Get("X-User"); return ports.Actor{ID: u}, u != "" },
		Admin:  func(c fiber.Ctx) error { return c.Next() },
		Config: platform.Config{PublicURL: "https://preflight.example", SCIMToken: "tok"},
	})
	require.NoError(t, err)
	t.Cleanup(func() { p.Stop(context.Background()) })
	require.NotNil(t, p.Dead.Vis)
	require.NotNil(t, p.Dead.Audit)

	r := httptest.NewRequest("PUT", "/api/v1/admin/notification-settings", strings.NewReader(`{"smtp_enabled":false}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-User", org.Karim)
	resp, err := app.Test(r, fiber.TestConfig{Timeout: 20 * time.Second})
	require.NoError(t, err)
	b, _ := io.ReadAll(resp.Body)
	require.Equal(t, 200, resp.StatusCode, string(b))
	require.Equal(t, []string{"settings.notifications_changed"}, rec.Actions())
}
