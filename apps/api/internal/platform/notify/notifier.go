// Package notify turns domain events into email, Teams cards and in-app notifications, de-duplicated by
// (event, recipient, channel, kind), with retry, read receipts and failure metrics.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/visibility"
)

type Config struct {
	PublicURL   string        // https://preflight.atrix.dev
	ActionPath  string        // confirm screen route prefix, default /action
	RequestPath string        // plain request link, default /requests
	TokenTTL    time.Duration // default 7 days
	MaxAttempts int           // delivery attempts per notification, default 5
	EnvTeamsURL string        // fallback when admin settings carry none
	DefaultFrom string
}

func (c *Config) defaults() {
	if c.ActionPath == "" {
		c.ActionPath = "/action"
	}
	if c.RequestPath == "" {
		c.RequestPath = "/requests"
	}
	if c.TokenTTL == 0 {
		c.TokenTTL = 7 * 24 * time.Hour
	}
	if c.MaxAttempts == 0 {
		c.MaxAttempts = 5
	}
	if c.DefaultFrom == "" {
		c.DefaultFrom = "Preflight <preflight@orvane.example>"
	}
	c.PublicURL = strings.TrimRight(c.PublicURL, "/")
}

type Notifier struct {
	Pool    *pgxpool.Pool
	Mailer  Mailer
	Teams   TeamsPoster
	Tokens  TokenIssuer
	Cfg     Config
	Clock   clock.Clock
	Metrics *telemetry.Metrics
	Log     *slog.Logger
	// OnCreated is called after an in-app notification row is written (SSE notification.created).
	OnCreated func(recipientID, notificationID string)
	look      lookup
}

func New(n Notifier) *Notifier {
	n.Cfg.defaults()
	if n.Clock == nil {
		n.Clock = clock.Real{}
	}
	if n.Tokens == nil {
		n.Tokens = PGTokens{}
	}
	if n.Teams == nil {
		n.Teams = HTTPTeams{}
	}
	if n.Log == nil {
		n.Log = slog.Default()
	}
	n.look = lookup{pool: n.Pool}
	return &n
}

func (n *Notifier) now() time.Time { return n.Clock.Now() }

// EventTypes are the events the notifier consumes.
var EventTypes = []string{
	cloudevent.RequestSubmitted, cloudevent.StepActivated, cloudevent.StepApproved, cloudevent.StepRejected,
	cloudevent.ChangesRequested, cloudevent.AmountRevised, cloudevent.RequestApproved, cloudevent.InvoiceMatched,
	cloudevent.PaymentRecorded, cloudevent.ApprovalOverdue, cloudevent.DelegationStarted, cloudevent.DelegationEnded,
	cloudevent.UserDeprovisioned, cloudevent.RenewalRequestMade,
	cloudevent.RequestWithdrawn, cloudevent.RequestCancelled,
}

type settings struct {
	TeamsURL string
	From     string
	SMTP     bool
}

func (n *Notifier) settings(ctx context.Context) settings {
	s := settings{From: n.Cfg.DefaultFrom, SMTP: true, TeamsURL: n.Cfg.EnvTeamsURL}
	var url, from *string
	var smtp bool
	if err := n.Pool.QueryRow(ctx, `SELECT teams_webhook_url, email_from, smtp_enabled FROM notification_settings WHERE id = 1`).Scan(&url, &from, &smtp); err == nil {
		s.SMTP = smtp
		if from != nil && *from != "" {
			s.From = "Preflight <" + *from + ">"
		}
		if url != nil && strings.TrimSpace(*url) != "" {
			s.TeamsURL = strings.TrimSpace(*url)
		}
	}
	return s
}

// Handle is the bus consumer. Delivery failures do not fail the event: they are recorded on the
// notification row and retried by RetryDue, so one dead SMTP server never dead-letters the event stream.
func (n *Notifier) Handle(ctx context.Context, ev cloudevent.Event) error {
	intents, err := n.intentsFor(ctx, ev)
	if err != nil {
		if errors.Is(err, errNoRow) {
			// The referenced request or user is gone; nothing a retry can fix.
			n.Log.WarnContext(ctx, "notification skipped: subject missing", "event_id", ev.ID, "err", err.Error())
			return nil
		}
		return err
	}
	set := n.settings(ctx)
	for _, in := range intents {
		if err := n.deliver(ctx, ev, in, set); err != nil {
			return err
		}
	}
	return nil
}

func (n *Notifier) channels(in Intent, set settings) []string {
	ch := []string{"inapp"}
	if set.SMTP {
		ch = append(ch, "email")
	}
	if in.Teams {
		ch = append(ch, "teams")
	}
	return ch
}

type stored struct {
	HTML    string         `json:"html,omitempty"`
	Card    map[string]any `json:"card,omitempty"`
	Link    string         `json:"link,omitempty"`
	Stored  bool           `json:"stored_only,omitempty"`
	Message *Message       `json:"message,omitempty"`
}

func (n *Notifier) deliver(ctx context.Context, ev cloudevent.Event, in Intent, set settings) error {
	rec, err := n.look.user(ctx, in.RecipientID)
	if err != nil {
		if errors.Is(err, errNoRow) {
			return nil
		}
		return err
	}
	if !rec.Active {
		return nil
	}
	for _, ch := range n.channels(in, set) {
		id, err := n.claim(ctx, ev, in, rec, ch)
		if err != nil {
			return err
		}
		if id == "" {
			continue // already handled: de-duplicated
		}
		if ch == "inapp" && n.OnCreated != nil {
			n.OnCreated(in.RecipientID, id)
		}
		if err := n.send(ctx, id); err != nil {
			n.Log.WarnContext(ctx, "notification send failed", "notification_id", id, "channel", ch, "err", err.Error())
		}
	}
	return nil
}

// claim inserts the notification row (the de-duplication point) and renders its content in one transaction.
// It returns "" when the (event, recipient, channel, kind) combination already exists.
func (n *Notifier) claim(ctx context.Context, ev cloudevent.Event, in Intent, rec UserInfo, ch string) (string, error) {
	tx, err := n.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var reqID any
	if in.RequestID != "" {
		reqID = in.RequestID
		var sensitive bool
		if err := tx.QueryRow(ctx, `SELECT sensitive FROM requests WHERE id = $1`, in.RequestID).Scan(&sensitive); err == nil && sensitive {
			in.Msg = sensitiveEnvelope(in.Kind, in.Msg)
			own, err := (&visibility.Checker{Pool: n.Pool}).CanSee(ctx, in.RecipientID, in.RequestID)
			if err != nil {
				return "", err
			}
			if !own {
				in.Msg = contentFree(in.Msg)
			}
		}
	}
	var id string
	err = tx.QueryRow(ctx, `
INSERT INTO notifications (event_id, recipient_id, channel, kind, request_id, subject, body, status)
VALUES ($1,$2,$3,$4,$5,$6,'', 'queued')
ON CONFLICT (event_id, recipient_id, channel, kind) DO NOTHING RETURNING id::text`,
		ev.ID, in.RecipientID, ch, in.Kind, reqID, in.Msg.Subject).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	msg := in.Msg
	link := ""
	switch {
	case in.StepID != "" && ch != "inapp":
		raw, err := n.Tokens.Issue(ctx, tx, in.StepID, in.RecipientID, n.Cfg.TokenTTL)
		if err != nil {
			return "", fmt.Errorf("issue confirm token: %w", err)
		}
		link = n.Cfg.PublicURL + n.Cfg.ActionPath + "/" + raw
	case in.RequestID != "":
		link = n.Cfg.PublicURL + n.Cfg.RequestPath + "/" + in.RequestID
	default:
		link = n.Cfg.PublicURL
	}
	msg.CTAURL = link
	if msg.CTALabel == "" {
		msg.CTALabel = "Open Preflight"
	}
	body := RenderText(msg)
	payload := stored{Link: link}
	switch ch {
	case "email":
		h, err := RenderHTML(msg)
		if err != nil {
			return "", err
		}
		payload.HTML = h
	case "teams":
		payload.Card = AdaptiveCard(msg)
	}
	pj, _ := json.Marshal(payload)
	if _, err := tx.Exec(ctx, `UPDATE notifications SET body = $2, payload = $3 WHERE id = $1`, id, body, pj); err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

type row struct {
	ID, Channel, Subject, Body, RecipientEmail, RecipientName string
	Payload                                                   stored
	Attempts                                                  int
	EventTime                                                 time.Time
}

func (n *Notifier) load(ctx context.Context, tx pgx.Tx, id string) (row, error) {
	var r row
	var p []byte
	err := tx.QueryRow(ctx, `
SELECT n.id::text, n.channel, n.subject, n.body, COALESCE(n.payload, '{}'::jsonb), n.attempts, u.email, u.display_name, COALESCE((SELECT o.created_at FROM outbox o WHERE o.id = n.event_id), n.created_at)
FROM notifications n JOIN users u ON u.id = n.recipient_id WHERE n.id = $1 FOR UPDATE OF n SKIP LOCKED`, id).
		Scan(&r.ID, &r.Channel, &r.Subject, &r.Body, &p, &r.Attempts, &r.RecipientEmail, &r.RecipientName, &r.EventTime)
	if err != nil {
		return r, err
	}
	_ = json.Unmarshal(p, &r.Payload)
	return r, nil
}

// send delivers one notification row on its channel and records the outcome.
func (n *Notifier) send(ctx context.Context, id string) error {
	tx, err := n.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	r, err := n.load(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // another worker holds it
	}
	if err != nil {
		return err
	}
	set := n.settings(ctx)
	var sendErr error
	note := ""
	switch r.Channel {
	case "inapp":
	case "email":
		sendErr = n.Mailer.Send(ctx, Mail{From: set.From, To: r.RecipientEmail, ToName: r.RecipientName, Subject: r.Subject, Text: r.Body, HTML: r.Payload.HTML,
			Headers: map[string]string{"X-Preflight-Notification": r.ID}})
	case "teams":
		_, _ = tx.Exec(ctx, `
UPDATE notification_settings SET last_teams_payload = $1 WHERE id = 1
  AND NOT EXISTS (SELECT 1 FROM notifications n JOIN requests q ON q.id = n.request_id WHERE n.id = $2 AND q.sensitive)`, mustJSON(r.Payload.Card), r.ID)
		if set.TeamsURL == "" {
			note = "no Teams webhook configured: card stored and shown in the notifications view"
		} else {
			sendErr = n.Teams.Post(ctx, set.TeamsURL, r.Payload.Card)
		}
	}
	now := n.now()
	if sendErr != nil {
		attempts := r.Attempts + 1
		var next any
		if attempts < n.Cfg.MaxAttempts {
			next = now.Add(retryDelay(attempts))
		}
		_, err = tx.Exec(ctx, `UPDATE notifications SET status='failed', attempts=$2, error=$3, next_attempt_at=$4 WHERE id=$1`, r.ID, attempts, truncate(sendErr.Error(), 500), next)
		if err == nil {
			err = tx.Commit(ctx)
		}
		n.Metrics.NotificationFailed(ctx, r.Channel)
		if err != nil {
			return err
		}
		return sendErr
	}
	_, err = tx.Exec(ctx, `UPDATE notifications SET status='sent', attempts=attempts+1, error=NULLIF($2,''), sent_at=$3, next_attempt_at=NULL WHERE id=$1`, r.ID, note, now)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	n.Metrics.NotificationSent(ctx, r.Channel)
	if r.Channel != "inapp" {
		n.Metrics.NotificationDelivered(ctx, r.Channel, now.Sub(r.EventTime))
	}
	return nil
}

func retryDelay(attempts int) time.Duration {
	switch attempts {
	case 1:
		return time.Minute
	case 2:
		return 5 * time.Minute
	case 3:
		return 15 * time.Minute
	}
	return time.Hour
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// RetryDue re-sends failed notifications whose backoff has elapsed, and queued ones the first attempt missed.
func (n *Notifier) RetryDue(ctx context.Context) (int, error) {
	rows, err := n.Pool.Query(ctx, `
SELECT id::text FROM notifications
WHERE channel IN ('email','teams') AND attempts < $1 AND body <> ''
  AND ((status = 'failed' AND (next_attempt_at IS NULL OR next_attempt_at <= $2)) OR (status = 'queued' AND created_at < $2 - interval '1 minute'))
ORDER BY created_at LIMIT 100`, n.Cfg.MaxAttempts, n.now())
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	ok := 0
	for _, id := range ids {
		if err := n.send(ctx, id); err == nil {
			ok++
		}
	}
	return ok, nil
}

// sensitiveSubjects are the only subjects a sensitive request may use. A subject travels through mail servers, phone
// lock screens and the admin notifications view, so it carries no request number, title, name or amount.
var sensitiveSubjects = map[string]string{
	"approval_requested": "A request needs your approval",
	"reminder":           "Reminder: a request is waiting for you",
	"escalation":         "A request has waited too long",
	"submitted":          "Your request is submitted",
	"step_approved":      "A step of your request is approved",
	"rejected":           "Your request was not approved",
	"changes_requested":  "Changes are requested on your request",
	"approved":           "Your request is approved",
	"paid":               "Your request is paid",
}

// contentFree is the message to someone who may read the request only inside Preflight, where the read is recorded.
func contentFree(m Message) Message {
	return Message{Subject: m.Subject, Preheader: m.Preheader, Heading: m.Subject, CTALabel: m.CTALabel, Footer: m.Footer,
		Lines: []string{"It is restricted, so nothing about it is sent by message. Open Preflight to read it; reading it while covering is recorded."}}
}

// sensitiveEnvelope replaces the subject and preheader of a message about a sensitive request. The body, which only
// its recipient and the people entitled to the request can reach, still carries the details behind the sign-in link.
func sensitiveEnvelope(kind string, m Message) Message {
	subj, ok := sensitiveSubjects[kind]
	if !ok {
		subj = "A request needs your attention"
	}
	m.Subject = subj
	m.Preheader = "Open Preflight to see the details."
	return m
}
