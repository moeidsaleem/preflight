package deadletter_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/deadletter"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/visibility"
)

func TestMain(m *testing.M) {
	c := m.Run()
	dbtest.Terminate()
	os.Exit(c)
}

type okBus struct{}

func (okBus) Deliver(context.Context, string, cloudevent.Event) error { return nil }

func TestDeadLetterViewsFollowRequestVisibilityAndReplayIsAudited(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	sens := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 123456700, "USD", 1, true)
	open := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100000, "USD", 1, false)
	store := deadletter.NewStore(pool)
	ctx := context.Background()
	for _, r := range []testkit.Req{sens, open} {
		ev := testkit.Event(t, cloudevent.RequestSubmitted, r.ID, map[string]any{"request_id": r.ID, "number": r.Number, "total_usd_minor": 123456700})
		require.NoError(t, store.Put(ctx, "notifier", ev, errors.New("smtp refused for "+r.Number), 3))
	}
	rec := &testkit.RecAudit{}
	svc := &deadletter.Service{Store: store, Bus: okBus{}, Audit: rec, Vis: &visibility.Checker{Pool: pool},
		Auth: func(c fiber.Ctx) (ports.Actor, bool) { u := c.Get("X-User"); return ports.Actor{ID: u}, u != "" }}
	app := fiber.New()
	svc.Routes(app.Group("/api/v1"), func(c fiber.Ctx) error { return c.Next() })
	call := func(method, path, user string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(""))
		r.Header.Set("X-User", user)
		resp, err := app.Test(r, fiber.TestConfig{Timeout: 20 * time.Second})
		require.NoError(t, err)
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	code, body := call("GET", "/api/v1/admin/dead-letters", org.Karim)
	require.Equal(t, 200, code, body)
	require.NotContains(t, body, sens.Number, "the administrator may not read the sensitive request, and the view says nothing about it")
	require.Contains(t, body, open.Number)
	var list []deadletter.Record
	require.NoError(t, json.Unmarshal([]byte(body), &list))
	require.Len(t, list, 2)
	var sensID, openID string
	for _, r := range list {
		if r.Redacted {
			sensID = r.ID
			require.Equal(t, deadletter.HiddenError, r.Error)
		} else {
			openID = r.ID
		}
	}
	require.NotEmpty(t, sensID)
	require.NotEmpty(t, openID)

	code, body = call("GET", "/api/v1/admin/dead-letters/"+sensID, org.Karim)
	require.Equal(t, 200, code)
	require.NotContains(t, body, sens.Number)
	require.NotContains(t, body, "123456700")
	code, body = call("GET", "/api/v1/admin/dead-letters/"+openID, org.Karim)
	require.Equal(t, 200, code)
	require.Contains(t, body, open.Number)
	require.Contains(t, body, "123456700", "an ordinary request's event is shown in full")

	// the Finance head is entitled to a sensitive request and sees it
	code, body = call("GET", "/api/v1/admin/dead-letters/"+sensID, org.Tom)
	require.Equal(t, 200, code)
	require.Contains(t, body, sens.Number)

	// replay: audited with the actor, and a replay of nothing is not
	require.Empty(t, rec.Actions())
	code, body = call("POST", "/api/v1/admin/dead-letters/"+openID+"/replay", org.Karim)
	require.Equal(t, 202, code, body)
	require.Equal(t, []string{"deadletter.replayed"}, rec.Actions())
	require.Equal(t, org.Karim, rec.Entries[0].ActorID)
	require.Equal(t, openID, rec.Entries[0].EntityID)
	code, _ = call("POST", "/api/v1/admin/dead-letters/00000000-0000-0000-0000-000000000000/replay", org.Karim)
	require.Equal(t, 404, code)
	require.Len(t, rec.Actions(), 1)
	// an administrator can replay a hidden record without being shown what is in it
	code, _ = call("POST", "/api/v1/admin/dead-letters/"+sensID+"/replay", org.Karim)
	require.Equal(t, 202, code)
	require.Len(t, rec.Actions(), 2)
}
