package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/notify"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
)

func TestMain(m *testing.M) {
	c := m.Run()
	dbtest.Terminate()
	os.Exit(c)
}

type fakeMailer struct {
	mu   sync.Mutex
	sent []notify.Mail
	fail error
}

func (f *fakeMailer) Send(_ context.Context, m notify.Mail) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.sent = append(f.sent, m)
	return nil
}
func (f *fakeMailer) to() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, m := range f.sent {
		out = append(out, m.To)
	}
	return out
}

type fakeTeams struct {
	mu    sync.Mutex
	posts []map[string]any
	urls  []string
}

func (f *fakeTeams) Post(_ context.Context, url string, p map[string]any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.posts = append(f.posts, p)
	f.urls = append(f.urls, url)
	return nil
}

type env struct {
	n    *notify.Notifier
	mail *fakeMailer
	team *fakeTeams
	org  testkit.Org
	pool interface{}
	clk  *clock.Fake
}

func setup(t *testing.T) (*env, func() testkit.Org) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	e := &env{mail: &fakeMailer{}, team: &fakeTeams{}, org: org, clk: clock.NewFake(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))}
	e.n = notify.New(notify.Notifier{Pool: pool, Mailer: e.mail, Teams: e.team, Clock: e.clk, Cfg: notify.Config{PublicURL: "https://preflight.atrix.dev"}})
	e.pool = pool
	return e, func() testkit.Org { return org }
}

func stepEvent(t *testing.T, typ string, req testkit.Req, stepID, approver string, extra map[string]any) cloudevent.Event {
	d := map[string]any{"request_id": req.ID, "number": req.Number, "revision_id": req.RevisionID, "actor_id": approver, "step_id": stepID, "approver_id": approver, "kind": "it"}
	for k, v := range extra {
		d[k] = v
	}
	return testkit.Event(t, typ, req.ID, d)
}

func TestApprovalEmailTeamsAndConfirmLink(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	mail, teams := &fakeMailer{}, &fakeTeams{}
	n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: teams, Cfg: notify.Config{PublicURL: "https://preflight.atrix.dev"}})
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 1200000, "USD", 36, false)
	step := testkit.AddStep(t, pool, req, 1, "it", org.Daniel, "pending", time.Now())
	ev := stepEvent(t, cloudevent.StepActivated, req, step, org.Daniel, nil)

	require.NoError(t, n.Handle(context.Background(), ev))

	require.Equal(t, []string{"daniel.reyes@orvane.example"}, mail.to())
	m := mail.sent[0]
	require.Contains(t, m.Subject, "Approval needed")
	require.Contains(t, m.Subject, req.Number)
	require.Contains(t, m.HTML, "#2d5167", "steel blue accent")
	require.Contains(t, m.HTML, "#f4f0ea", "beige background")
	require.Contains(t, m.HTML, "Switzer", "design font stack")
	require.Contains(t, m.Text, "Review and decide:")
	require.Contains(t, m.HTML, "Step 1 of 1")
	require.Contains(t, m.Text, "over 36 months")

	// the link is a confirm-screen route carrying a single-use token whose hash is stored; it is a GET-safe URL by design
	var link string
	for _, l := range strings.Fields(m.Text) {
		if strings.HasPrefix(l, "https://preflight.atrix.dev/action/") {
			link = l
		}
	}
	require.NotEmpty(t, link)
	require.Equal(t, 2, testkit.Count(t, pool, `SELECT count(*) FROM action_tokens WHERE step_id=$1 AND user_id=$2 AND used_at IS NULL`, step, org.Daniel), "one single-use token per channel (email, Teams)")
	require.NotContains(t, m.HTML, "approve=1", "links never carry an action")

	// Teams: no webhook configured -> card stored for the admin view, not lost
	require.Empty(t, teams.posts)
	var card []byte
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT last_teams_payload FROM notification_settings`).Scan(&card))
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(card, &parsed))
	require.Equal(t, "message", parsed["type"])
	require.Contains(t, string(card), "application/vnd.microsoft.card.adaptive")
	require.Contains(t, string(card), "Action.OpenUrl")
	require.Equal(t, 1, testkit.Count(t, pool, `SELECT count(*) FROM notifications WHERE channel='teams' AND status='sent' AND error LIKE 'no Teams webhook%'`))

	// with a webhook, the card is posted
	testkit.Exec(t, pool, `UPDATE notification_settings SET teams_webhook_url='https://example.webhook.office.com/x'`)
	ev2 := stepEvent(t, cloudevent.StepActivated, req, step, org.Daniel, nil)
	require.NoError(t, n.Handle(context.Background(), ev2))
	require.Len(t, teams.posts, 1)
	require.Equal(t, "https://example.webhook.office.com/x", teams.urls[0])
}

func TestDuplicateEventDoesNotNotifyTwice(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	mail := &fakeMailer{}
	n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100000, "USD", 1, false)
	step := testkit.AddStep(t, pool, req, 1, "it", org.Daniel, "pending", time.Now())
	ev := stepEvent(t, cloudevent.StepActivated, req, step, org.Daniel, nil)
	for i := 0; i < 5; i++ {
		require.NoError(t, n.Handle(context.Background(), ev))
	}
	require.Len(t, mail.sent, 1)
	require.Equal(t, 1, testkit.Count(t, pool, `SELECT count(*) FROM notifications WHERE event_id=$1 AND channel='email'`, ev.ID))
	require.Equal(t, 2, testkit.Count(t, pool, `SELECT count(*) FROM action_tokens`), "no extra tokens minted for the duplicates")
}

func TestActiveDelegateIsAskedToo(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	mail := &fakeMailer{}
	n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	testkit.Exec(t, pool, `INSERT INTO delegations (delegator_id, delegate_id, starts_at, ends_at, created_by) VALUES ($1,$2, now()-interval '1 day', now()+interval '2 days', $1)`, org.Nadia, org.Omar)
	req := testkit.NewRequest(t, pool, org, org.Priya, org.CatTravel, "in_review", 900000, "USD", 1, false)
	step := testkit.AddStep(t, pool, req, 1, "coo", org.Nadia, "pending", time.Now())
	ev := stepEvent(t, cloudevent.StepActivated, req, step, org.Nadia, map[string]any{"kind": "coo"})
	require.NoError(t, n.Handle(context.Background(), ev))
	require.ElementsMatch(t, []string{"nadia.frost@orvane.example", "omar.haddad@orvane.example"}, mail.to())
	var omarMsg notify.Mail
	for _, m := range mail.sent {
		if m.To == "omar.haddad@orvane.example" {
			omarMsg = m
		}
	}
	require.Contains(t, omarMsg.Text, "covering for Nadia Frost")
}

func TestRejectionCarriesReasonToRequester(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	mail := &fakeMailer{}
	n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "rejected", 100000, "USD", 1, false)
	step := testkit.AddStep(t, pool, req, 1, "it", org.Daniel, "rejected", time.Now())
	ev := stepEvent(t, cloudevent.StepRejected, req, step, org.Daniel, map[string]any{"reason": "Duplicates the existing licence"})
	require.NoError(t, n.Handle(context.Background(), ev))
	require.Equal(t, []string{"leila.kabila@orvane.example"}, mail.to())
	require.Contains(t, mail.sent[0].Text, "Duplicates the existing licence")
	require.Contains(t, mail.sent[0].HTML, "Duplicates the existing licence")
	require.Equal(t, 0, testkit.Count(t, pool, `SELECT count(*) FROM action_tokens`), "no link that could act")
}

func TestApprovedGoesToRequesterAndFinanceButSensitiveStaysPrivate(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	mail := &fakeMailer{}
	n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "approved", 100000, "USD", 1, false)
	require.NoError(t, n.Handle(context.Background(), testkit.Event(t, cloudevent.RequestApproved, req.ID, map[string]any{"request_id": req.ID})))
	require.ElementsMatch(t, []string{"leila.kabila@orvane.example", "tom.becker@orvane.example", "sofia.marin@orvane.example", "nadia.frost@orvane.example"}[:3], mail.to()[:3])
	require.Len(t, mail.to(), 3)

	mail2 := &fakeMailer{}
	n2 := notify.New(notify.Notifier{Pool: pool, Mailer: mail2, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
	sens := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "approved", 100000, "USD", 1, true)
	require.NoError(t, n2.Handle(context.Background(), testkit.Event(t, cloudevent.RequestApproved, sens.ID, map[string]any{"request_id": sens.ID})))
	require.Equal(t, []string{"leila.kabila@orvane.example"}, mail2.to(), "sensitive request: no broadcast to Finance")
}

func TestFailureIsRecordedRetriedWithBackoffAndCounted(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	clk := clock.NewFake(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))
	mail := &fakeMailer{fail: errors.New("smtp: connection refused")}
	n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: &fakeTeams{}, Clock: clk, Cfg: notify.Config{PublicURL: "https://x"}})
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100000, "USD", 1, false)
	step := testkit.AddStep(t, pool, req, 1, "it", org.Daniel, "pending", clk.Now())
	ev := stepEvent(t, cloudevent.StepActivated, req, step, org.Daniel, nil)

	require.NoError(t, n.Handle(context.Background(), ev), "a failing channel never fails the event")
	require.Equal(t, 1, testkit.Count(t, pool, `SELECT count(*) FROM notifications WHERE channel='email' AND status='failed' AND attempts=1 AND error LIKE '%connection refused%'`))
	require.Equal(t, 1, testkit.Count(t, pool, `SELECT count(*) FROM notifications WHERE channel='inapp' AND status='sent'`), "in-app notification still lands")

	sent, err := n.RetryDue(context.Background())
	require.NoError(t, err)
	require.Zero(t, sent, "backoff not elapsed")
	mail.mu.Lock()
	mail.fail = nil
	mail.mu.Unlock()
	clk.Advance(2 * time.Minute)
	sent, err = n.RetryDue(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, sent)
	require.Equal(t, []string{"daniel.reyes@orvane.example"}, mail.to())
	require.Equal(t, 1, testkit.Count(t, pool, `SELECT count(*) FROM notifications WHERE channel='email' AND status='sent'`))
}

func TestGivesUpAfterMaxAttempts(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	clk := clock.NewFake(time.Now())
	mail := &fakeMailer{fail: errors.New("down")}
	n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: &fakeTeams{}, Clock: clk, Cfg: notify.Config{PublicURL: "https://x", MaxAttempts: 3}})
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100000, "USD", 1, false)
	step := testkit.AddStep(t, pool, req, 1, "it", org.Daniel, "pending", clk.Now())
	require.NoError(t, n.Handle(context.Background(), stepEvent(t, cloudevent.StepActivated, req, step, org.Daniel, nil)))
	for i := 0; i < 6; i++ {
		clk.Advance(2 * time.Hour)
		_, _ = n.RetryDue(context.Background())
	}
	require.Equal(t, 1, testkit.Count(t, pool, `SELECT count(*) FROM notifications WHERE channel='email' AND status='failed' AND attempts=3`))
}

func TestReadReceipts(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 100000, "USD", 1, false)
	testkit.AddStep(t, pool, req, 1, "line_manager", org.Mia, "approved", time.Now())
	testkit.AddStep(t, pool, req, 2, "it", org.Daniel, "pending", time.Now())
	rc := &notify.Receipts{Pool: pool}
	list, err := rc.List(context.Background(), req.ID)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Nil(t, list[1].FirstSeen, "Daniel has not opened it yet")

	first, err := rc.Record(context.Background(), req.ID, org.Daniel, "confirm_screen")
	require.NoError(t, err)
	require.True(t, first)
	first, err = rc.Record(context.Background(), req.ID, org.Daniel, "explicit")
	require.NoError(t, err)
	require.False(t, first)
	list, _ = rc.List(context.Background(), req.ID)
	require.NotNil(t, list[1].FirstSeen)
	require.Equal(t, "Daniel Reyes", list[1].Name)
	require.Equal(t, 2, list[1].SeenCount)
	require.Equal(t, "confirm_screen", *list[1].Via, "the first source is kept")
}

func TestRenderedMailHasTextAndHTMLAndNoActionLinks(t *testing.T) {
	m := notify.Message{Subject: "s", Heading: "Your approval is needed", Lines: []string{"Line one."}, Facts: []notify.Fact{{Label: "Amount", Value: "USD 1.00", Mono: true}},
		CTALabel: "Review and decide", CTAURL: "https://x/action/abc", Footer: "f"}
	h, err := notify.RenderHTML(m)
	require.NoError(t, err)
	require.Contains(t, h, "DM Mono")
	require.Contains(t, h, `href="https://x/action/abc"`)
	require.Contains(t, notify.RenderText(m), "Review and decide: https://x/action/abc")
	card := notify.AdaptiveCard(m)
	b, _ := json.Marshal(card)
	require.NotContains(t, string(b), "Action.Submit", "the card only opens the confirm screen")
}

// Real SMTP: Mailpit in a container, read back through its API.
func TestMailpitReceivesMultipartMail(t *testing.T) {
	ctx := context.Background()
	if os.Getenv("PREFLIGHT_SKIP_DOCKER") == "1" {
		t.Skip("SKIPPED (not run): PREFLIGHT_SKIP_DOCKER=1")
	}
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{Started: true, ContainerRequest: testcontainers.ContainerRequest{
		Image: "axllent/mailpit:latest", ExposedPorts: []string{"1025/tcp", "8025/tcp"},
		WaitingFor: wait.ForHTTP("/livez").WithPort("8025/tcp").WithStartupTimeout(90 * time.Second),
	}})
	if err != nil {
		t.Skipf("SKIPPED (not run): mailpit container unavailable: %v", err)
	}
	t.Cleanup(func() { _ = c.Terminate(ctx) })
	host, _ := c.Host(ctx)
	smtpPort, _ := c.MappedPort(ctx, "1025/tcp")
	apiPort, _ := c.MappedPort(ctx, "8025/tcp")

	m := notify.SMTPMailer{Addr: fmt.Sprintf("%s:%s", host, smtpPort.Port())}
	html, _ := notify.RenderHTML(notify.Message{Subject: "Approval needed: PF-1001", Heading: "Your approval is needed", Lines: []string{"Ünïcode ok, CDF 12 000."}, CTALabel: "Review", CTAURL: "https://x/a/b", Footer: "f"})
	require.NoError(t, m.Send(ctx, notify.Mail{From: "Preflight <preflight@orvane.example>", To: "daniel.reyes@orvane.example", ToName: "Daniel Reyes", Subject: "Approval needed: PF-1001", Text: "plain body Ünïcode", HTML: html}))

	resp, err := http.Get(fmt.Sprintf("http://%s:%s/api/v1/messages", host, apiPort.Port()))
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var list struct {
		Total    int `json:"total"`
		Messages []struct {
			ID      string
			Subject string
			From    struct{ Address string }
			To      []struct{ Address, Name string }
		} `json:"messages"`
	}
	require.NoError(t, json.Unmarshal(body, &list))
	require.Equal(t, 1, list.Total)
	require.Equal(t, "Approval needed: PF-1001", list.Messages[0].Subject)
	require.Equal(t, "daniel.reyes@orvane.example", list.Messages[0].To[0].Address)
	resp, _ = http.Get(fmt.Sprintf("http://%s:%s/api/v1/message/%s", host, apiPort.Port(), list.Messages[0].ID))
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	require.Contains(t, string(body), "Your approval is needed")
	require.Contains(t, string(body), "plain body")
}

func TestWithdrawnAndCancelledTellRequesterAndCurrentApprover(t *testing.T) {
	for _, typ := range []string{cloudevent.RequestWithdrawn, cloudevent.RequestCancelled} {
		pool := dbtest.Pool(t)
		org := testkit.SeedOrg(t, pool)
		mail := &fakeMailer{}
		n := notify.New(notify.Notifier{Pool: pool, Mailer: mail, Teams: &fakeTeams{}, Cfg: notify.Config{PublicURL: "https://x"}})
		req := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "withdrawn", 100000, "USD", 1, false)
		testkit.AddStep(t, pool, req, 1, "line_manager", org.Mia, "approved", time.Now().Add(-2*time.Hour))
		testkit.AddStep(t, pool, req, 2, "it", org.Daniel, "superseded", time.Now().Add(-time.Hour)) // core supersedes the open step on withdraw
		ev := testkit.Event(t, typ, req.ID, map[string]any{"request_id": req.ID, "number": req.Number, "actor_id": org.Leila})
		require.NoError(t, n.Handle(context.Background(), ev))
		require.NoError(t, n.Handle(context.Background(), ev))
		require.ElementsMatch(t, []string{"leila.kabila@orvane.example", "daniel.reyes@orvane.example"}, mail.to(), typ)
		require.Equal(t, 0, testkit.Count(t, pool, `SELECT count(*) FROM action_tokens`), "nothing to act on")
	}
}
