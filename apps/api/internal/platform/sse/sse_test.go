package sse_test

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/sse"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/visibility"
)

func TestMain(m *testing.M) {
	c := m.Run()
	dbtest.Terminate()
	os.Exit(c)
}

type stream struct {
	mu     sync.Mutex
	events []string
	resp   *http.Response
}

func (s *stream) names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.events...)
}

func connect(t *testing.T, base, user string) *stream {
	req, _ := http.NewRequest("GET", base+"/events/stream", nil)
	req.Header.Set("X-Test-User", user)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	require.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))
	s := &stream{resp: resp}
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if n, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				s.mu.Lock()
				s.events = append(s.events, n)
				s.mu.Unlock()
			}
		}
	}()
	t.Cleanup(func() { _ = resp.Body.Close() })
	return s
}

func TestFanOutIsFilteredPerUserByVisibility(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	hub := sse.NewHub(&visibility.Checker{Pool: pool}, func(c fiber.Ctx) (ports.Actor, bool) {
		u := c.Get("X-Test-User")
		return ports.Actor{ID: u}, u != ""
	})
	hub.Heartbeat = 200 * time.Millisecond
	app := fiber.New()
	hub.Routes(app)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()
	t.Cleanup(func() { _ = app.Shutdown() })
	base := "http://" + ln.Addr().String()

	// unauthenticated is refused
	resp, err := http.Get(base + "/events/stream")
	require.NoError(t, err)
	require.Equal(t, 401, resp.StatusCode)

	leila := connect(t, base, org.Leila)
	mia := connect(t, base, org.Mia)     // Leila's manager
	nadia := connect(t, base, org.Nadia) // COO
	karim := connect(t, base, org.Karim) // admin
	priya := connect(t, base, org.Priya) // in Leila's reporting line (Mia's manager)
	omar := connect(t, base, org.Omar)   // unrelated manager
	daniel := connect(t, base, org.Daniel)
	require.Eventually(t, func() bool { return hub.Connected() == 7 }, 5*time.Second, 20*time.Millisecond)

	in := bus.NewInline(bus.Options{})
	in.Register(hub.Consumer())

	open := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 1000, "USD", 1, false)
	step := testkit.AddStep(t, pool, open, 1, "it", org.Daniel, "pending", time.Now())
	require.NoError(t, in.Publish(context.Background(), testkit.Event(t, cloudevent.StepActivated, open.ID,
		map[string]any{"request_id": open.ID, "step_id": step, "approver_id": org.Daniel, "kind": "it"})))

	has := func(s *stream, name string) bool {
		for _, n := range s.names() {
			if n == name {
				return true
			}
		}
		return false
	}
	require.Eventually(t, func() bool { return has(leila, "request.changed") && has(daniel, "approval.assigned") }, 5*time.Second, 20*time.Millisecond)
	time.Sleep(300 * time.Millisecond)
	for name, s := range map[string]*stream{"leila (requester)": leila, "mia (manager)": mia, "nadia (coo)": nadia, "karim (admin)": karim, "priya (reporting line)": priya, "daniel (approver)": daniel} {
		require.True(t, has(s, "request.changed"), name+" sees it")
	}
	require.False(t, has(omar, "request.changed"), "an unrelated manager is told nothing")
	require.True(t, has(daniel, "approval.assigned"))
	require.False(t, has(leila, "approval.assigned"), "approval.assigned goes to the approver only")

	// a sensitive request never reaches an admin, a manager above the requester, or an unrelated person
	sens := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 1000, "USD", 1, true)
	before := len(karim.names())
	beforeMia := len(mia.names())
	require.NoError(t, in.Publish(context.Background(), testkit.Event(t, cloudevent.StepApproved, sens.ID, map[string]any{"request_id": sens.ID})))
	require.Eventually(t, func() bool { return len(leila.names()) >= 2 }, 5*time.Second, 20*time.Millisecond)
	time.Sleep(300 * time.Millisecond)
	require.Equal(t, before, len(karim.names()), "admin does not see sensitive")
	require.Equal(t, beforeMia, len(mia.names()), "the manager does not see sensitive")
	require.True(t, len(nadia.names()) >= 2, "the COO does")

	// leaving the stream frees the slot
	_ = leila.resp.Body.Close()
	require.Eventually(t, func() bool { return hub.Connected() < 7 }, 5*time.Second, 50*time.Millisecond)
}
