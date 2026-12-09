package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

var stateChanging = map[string]bool{fiber.MethodPost: true, fiber.MethodPut: true, fiber.MethodPatch: true, fiber.MethodDelete: true}

// idempotent makes every state-changing call safe to repeat (architecture.md section 1).
// The key row and the command share one transaction: either both happen or neither does.
// Same key and same request: the stored response is replayed. Same key and a different request: 422.
// A duplicate that arrives while the first is still running waits for it, then replays.
func (s *Server) idempotent(c fiber.Ctx) error {
	if !stateChanging[c.Method()] {
		return c.Next()
	}
	key := strings.TrimSpace(c.Get("Idempotency-Key"))
	if _, err := uuid.Parse(key); err != nil {
		return &app.Problem{Status: http.StatusUnprocessableEntity, Code: "idempotency_key_required", Title: "Send an Idempotency-Key",
			Detail: "Every change needs an Idempotency-Key header (a UUID, new for each action), so a retry or a double tap does not do it twice."}
	}
	u := me(c)
	h := sha256.New()
	h.Write([]byte(c.Method() + " " + c.Path() + "?" + string(c.Request().URI().QueryString()) + "\n" + c.Get("If-Match") + "\n"))
	h.Write(c.Body())
	hash := hex.EncodeToString(h.Sum(nil))
	route := c.Method() + " " + routeLabel(c)

	ctx := c.Context()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	tag, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (key, actor_id, route, request_hash, state) VALUES ($1,$2,$3,$4,'running') ON CONFLICT (key, actor_id) DO NOTHING`, key, u.ID, route, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 { // someone used this key; the insert waited for them to finish
		_ = tx.Rollback(ctx)
		done = true
		return s.replay(c, key, u.ID, hash)
	}
	c.SetContext(app.ContextWithIdempotencyKey(app.ContextWithTx(ctx, tx), key))
	if err := c.Next(); err != nil {
		return err
	}
	status := c.Response().StatusCode()
	if status >= 400 {
		return nil // failed commands leave no key behind: a corrected retry is a new attempt
	}
	body := c.Response().Body()
	var stored any
	if len(body) > 0 && json.Valid(body) {
		stored = json.RawMessage(append([]byte(nil), body...))
	}
	if _, err := tx.Exec(ctx, `UPDATE idempotency_keys SET state='done', status_code=$3, response_body=$4::jsonb WHERE key=$1 AND actor_id=$2`, key, u.ID, status, nullable(stored)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	done = true
	return nil
}

func nullable(v any) any {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *Server) replay(c fiber.Ctx, key, actor, hash string) error {
	var storedHash, state string
	var status *int
	var body []byte
	err := s.Pool.QueryRow(c.Context(), `SELECT request_hash, state, status_code, response_body FROM idempotency_keys WHERE key=$1 AND actor_id=$2`, key, actor).Scan(&storedHash, &state, &status, &body)
	if err == pgx.ErrNoRows {
		return &app.Problem{Status: 409, Code: "idempotency_in_flight", Title: "Still working on that", Detail: "A request with this key is still running. Try again in a moment."}
	}
	if err != nil {
		return err
	}
	if storedHash != hash {
		return &app.Problem{Status: 422, Code: "idempotency_conflict", Title: "That key was used for something else", Detail: "This Idempotency-Key already belongs to a different request. Use a new key for a new action."}
	}
	if state != "done" || status == nil {
		return &app.Problem{Status: 409, Code: "idempotency_in_flight", Title: "Still working on that", Detail: "A request with this key is still running. Try again in a moment."}
	}
	c.Set("Idempotent-Replay", "true")
	c.Set(fiber.HeaderContentType, "application/json")
	if len(body) == 0 {
		return c.SendStatus(*status)
	}
	return c.Status(*status).Send(body)
}
