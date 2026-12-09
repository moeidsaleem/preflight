package notify

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/visibility"
)

// HTTP mounts the notification, receipt and settings endpoints.
type HTTP struct {
	N        *Notifier
	Receipts *Receipts
	Vis      *visibility.Checker
	Auth     ports.Auth
	Admin    fiber.Handler // enforces the admin role
	Audit    ports.Auditor // nil: settings changes are not audited (tests only)
}

func (h *HTTP) actor(c fiber.Ctx) (ports.Actor, error) {
	a, ok := h.Auth(c)
	if !ok {
		return a, fiber.ErrUnauthorized
	}
	return a, nil
}

type notificationOut struct {
	ID        string          `json:"id"`
	Channel   string          `json:"channel"`
	Kind      string          `json:"kind"`
	RequestID *string         `json:"request_id"`
	Subject   string          `json:"subject"`
	Body      string          `json:"body"`
	Status    string          `json:"status"`
	SentAt    *time.Time      `json:"sent_at"`
	ReadAt    *time.Time      `json:"read_at"`
	CreatedAt time.Time       `json:"created_at"`
	Recipient string          `json:"recipient,omitempty"`
	Error     *string         `json:"error,omitempty"`
	Attempts  int             `json:"attempts,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

func (h *HTTP) Routes(r fiber.Router) {
	r.Get("/notifications", func(c fiber.Ctx) error {
		a, err := h.actor(c)
		if err != nil {
			return err
		}
		rows, err := h.N.Pool.Query(c.Context(), `
SELECT id::text, channel, kind, request_id::text, subject, body, status, sent_at, read_at, created_at
FROM notifications WHERE recipient_id = $1 AND channel = 'inapp' ORDER BY created_at DESC LIMIT 50`, a.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		out := []notificationOut{}
		for rows.Next() {
			var o notificationOut
			if err := rows.Scan(&o.ID, &o.Channel, &o.Kind, &o.RequestID, &o.Subject, &o.Body, &o.Status, &o.SentAt, &o.ReadAt, &o.CreatedAt); err != nil {
				return err
			}
			out = append(out, o)
		}
		h.redactHidden(c.Context(), a.ID, out)
		return c.JSON(out)
	})
	r.Post("/notifications/:id/read", func(c fiber.Ctx) error {
		a, err := h.actor(c)
		if err != nil {
			return err
		}
		tag, err := h.N.Pool.Exec(c.Context(), `UPDATE notifications SET status='read', read_at = COALESCE(read_at, now()) WHERE id = $1 AND recipient_id = $2`, c.Params("id"), a.ID)
		if err != nil {
			return fiber.NewError(fiber.StatusNotFound, "notification not found")
		}
		if tag.RowsAffected() == 0 {
			return fiber.NewError(fiber.StatusNotFound, "notification not found")
		}
		return c.SendStatus(fiber.StatusNoContent)
	})
	// Admin view: every notification with failures and the stored Teams card, so the demo shows the card without a webhook.
	r.Get("/admin/notifications", h.Admin, func(c fiber.Ctx) error {
		q := `SELECT n.id::text, n.channel, n.kind, n.request_id::text, n.subject, n.body, n.status, n.sent_at, n.read_at, n.created_at, u.display_name, n.error, n.attempts, COALESCE(n.payload,'{}'::jsonb)
FROM notifications n JOIN users u ON u.id = n.recipient_id`
		args := []any{}
		var where []string
		if ch := c.Query("channel"); ch != "" {
			args = append(args, ch)
			where = append(where, "n.channel = $"+itoa(len(args)))
		}
		if st := c.Query("status"); st != "" {
			args = append(args, st)
			where = append(where, "n.status = $"+itoa(len(args)))
		}
		if len(where) > 0 {
			q += " WHERE " + strings.Join(where, " AND ")
		}
		q += " ORDER BY n.created_at DESC LIMIT 200"
		rows, err := h.N.Pool.Query(c.Context(), q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		out := []notificationOut{}
		for rows.Next() {
			var o notificationOut
			var p []byte
			if err := rows.Scan(&o.ID, &o.Channel, &o.Kind, &o.RequestID, &o.Subject, &o.Body, &o.Status, &o.SentAt, &o.ReadAt, &o.CreatedAt, &o.Recipient, &o.Error, &o.Attempts, &p); err != nil {
				return err
			}
			if o.Channel == "teams" {
				o.Payload = p
			}
			out = append(out, o)
		}
		a, err := h.actor(c)
		if err != nil {
			return err
		}
		h.redactHidden(c.Context(), a.ID, out)
		return c.JSON(out)
	})
	r.Get("/admin/notification-settings", h.Admin, func(c fiber.Ctx) error {
		s, err := h.readSettings(c)
		if err != nil {
			return err
		}
		return c.JSON(s)
	})
	r.Put("/admin/notification-settings", h.Admin, func(c fiber.Ctx) error {
		var in struct {
			TeamsWebhookURL *string `json:"teams_webhook_url"`
			EmailFrom       *string `json:"email_from"`
			SMTPEnabled     *bool   `json:"smtp_enabled"`
		}
		if err := json.Unmarshal(c.Body(), &in); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid JSON")
		}
		if in.TeamsWebhookURL != nil && *in.TeamsWebhookURL != "" && !strings.HasPrefix(*in.TeamsWebhookURL, "https://") {
			return fiber.NewError(fiber.StatusUnprocessableEntity, "teams_webhook_url must be an https URL")
		}
		a, err := h.actor(c)
		if err != nil {
			return err
		}
		tx, err := h.N.Pool.Begin(c.Context())
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(c.Context()) }()
		if _, err := tx.Exec(c.Context(), `
UPDATE notification_settings SET
  teams_webhook_url = CASE WHEN $1::boolean THEN NULLIF($2,'') ELSE teams_webhook_url END,
  email_from = COALESCE($3, email_from), smtp_enabled = COALESCE($4, smtp_enabled) WHERE id = 1`,
			in.TeamsWebhookURL != nil, deref(in.TeamsWebhookURL), in.EmailFrom, in.SMTPEnabled); err != nil {
			return err
		}
		if h.Audit != nil {
			// The webhook URL carries a secret: the audit row records that it changed and whether one is set, never the value.
			data := map[string]any{"teams_webhook_changed": in.TeamsWebhookURL != nil, "email_from_changed": in.EmailFrom != nil, "smtp_enabled_changed": in.SMTPEnabled != nil}
			if in.TeamsWebhookURL != nil {
				data["teams_webhook_set"] = *in.TeamsWebhookURL != ""
			}
			if in.SMTPEnabled != nil {
				data["smtp_enabled"] = *in.SMTPEnabled
			}
			if err := h.Audit.Append(c.Context(), tx, ports.AuditEntry{ActorID: a.ID, ActorRole: "admin", Action: "settings.notifications_changed", EntityType: "notification_settings",
				Summary: "Notification settings changed" + teamsNote(in.TeamsWebhookURL), Data: data}); err != nil {
				return err
			}
		}
		if err := tx.Commit(c.Context()); err != nil {
			return err
		}
		s, err := h.readSettings(c)
		if err != nil {
			return err
		}
		return c.JSON(s)
	})
	r.Post("/requests/:id/seen", func(c fiber.Ctx) error {
		a, err := h.actor(c)
		if err != nil {
			return err
		}
		if err := h.mayView(c, a, c.Params("id")); err != nil {
			return err
		}
		first, err := h.Receipts.Record(c.Context(), c.Params("id"), a.ID, "explicit")
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"first": first})
	})
	r.Get("/requests/:id/receipts", func(c fiber.Ctx) error {
		a, err := h.actor(c)
		if err != nil {
			return err
		}
		if err := h.mayView(c, a, c.Params("id")); err != nil {
			return err
		}
		out, err := h.Receipts.List(c.Context(), c.Params("id"))
		if err != nil {
			return err
		}
		return c.JSON(out)
	})
}

// HiddenSubject replaces the subject of a notification about a request the viewer may not see.
const HiddenSubject = "Notification about a request you cannot see"

// redactHidden applies the same visibility rule the request itself has: where the viewer cannot see the request,
// the subject, body, error and stored Teams card are blanked, so a sensitive request leaks nothing through this list.
// It fails closed: if the rule cannot be evaluated the row is redacted.
func (h *HTTP) redactHidden(ctx context.Context, viewerID string, rows []notificationOut) {
	seen := map[string]bool{}
	for i := range rows {
		if rows[i].RequestID == nil {
			continue
		}
		rid := *rows[i].RequestID
		ok, known := seen[rid]
		if !known {
			var err error
			ok, err = h.Vis.CanSee(ctx, viewerID, rid)
			ok = ok && err == nil
			seen[rid] = ok
		}
		if !ok {
			rows[i].Subject, rows[i].Body, rows[i].Payload, rows[i].Error = HiddenSubject, "", nil, nil
		}
	}
}

func (h *HTTP) mayView(c fiber.Ctx, a ports.Actor, requestID string) error {
	ok, err := h.Vis.CanSee(c.Context(), a.ID, requestID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "request not found")
	}
	if !ok {
		return fiber.NewError(fiber.StatusNotFound, "request not found") // do not reveal that it exists
	}
	return nil
}

func (h *HTTP) readSettings(c fiber.Ctx) (fiber.Map, error) {
	var url, from *string
	var smtp bool
	var last []byte
	err := h.N.Pool.QueryRow(c.Context(), `SELECT teams_webhook_url, email_from, smtp_enabled, last_teams_payload FROM notification_settings WHERE id = 1`).Scan(&url, &from, &smtp, &last)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var lp any
	if len(last) > 0 {
		_ = json.Unmarshal(last, &lp)
	}
	return fiber.Map{"teams_webhook_url": url, "email_from": from, "smtp_enabled": smtp, "last_teams_payload": lp}, nil
}

func teamsNote(u *string) string {
	switch {
	case u == nil:
		return ""
	case *u == "":
		return " (Teams webhook removed)"
	}
	return " (Teams webhook replaced)"
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func itoa(n int) string {
	return string(rune('0' + n)) // n < 10 in this file
}
