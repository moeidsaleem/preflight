package deadletter

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

// Routes mounts the admin endpoints. admin must already enforce the admin role.
func (s *Service) Routes(r fiber.Router, admin fiber.Handler) {
	r.Get("/admin/dead-letters", admin, func(c fiber.Ctx) error {
		recs, err := s.Store.List(c.Context(), c.Query("include_replayed") == "true", 200)
		if err != nil {
			return err
		}
		a, ok := s.actor(c)
		if !ok {
			return fiber.ErrUnauthorized
		}
		for i := range recs {
			s.redactHidden(c.Context(), a.ID, &recs[i])
			recs[i].Event = nil // the list stays light; the id returns the full event
		}
		return c.JSON(recs)
	})
	r.Get("/admin/dead-letters/:id", admin, func(c fiber.Ctx) error {
		rec, err := s.Store.Get(c.Context(), c.Params("id"))
		if errors.Is(err, ErrNotFound) {
			return fiber.NewError(fiber.StatusNotFound, "dead letter not found")
		}
		if err != nil {
			return err
		}
		a, ok := s.actor(c)
		if !ok {
			return fiber.ErrUnauthorized
		}
		s.redactHidden(c.Context(), a.ID, &rec)
		return c.JSON(rec)
	})
	r.Post("/admin/dead-letters/:id/replay", admin, func(c fiber.Ctx) error {
		err := s.Replay(c.Context(), c.Params("id"))
		if aerr := s.audit(c, "deadletter.replayed", c.Params("id"), err); aerr != nil {
			return aerr
		}
		switch {
		case errors.Is(err, ErrNotFound):
			return fiber.NewError(fiber.StatusNotFound, "dead letter not found")
		case err != nil:
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"status": "failed", "error": err.Error()})
		}
		return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"status": "replayed"})
	})
}

// audit records an administrator's use of a dead-letter action in the hash-chained audit log.
// It runs after the action so the row says whether it worked; the action itself is not rolled back by an audit failure,
// which is why a failure here is returned to the caller instead of being swallowed.
func (s *Service) audit(c fiber.Ctx, action, id string, cause error) error {
	if s.Audit == nil || s.Auth == nil {
		return nil
	}
	a, ok := s.Auth(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	outcome := "replayed"
	switch {
	case errors.Is(cause, ErrNotFound):
		return nil
	case cause != nil:
		outcome = "failed"
	}
	tx, err := s.Store.pool.Begin(c.Context())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(c.Context()) }()
	if err := s.Audit.Append(c.Context(), tx, ports.AuditEntry{ActorID: a.ID, ActorRole: "admin", Action: action, EntityType: "dead_letter", EntityID: id,
		Summary: "Dead letter replayed by an administrator (" + outcome + ")", Data: map[string]any{"outcome": outcome}}); err != nil {
		return err
	}
	return tx.Commit(c.Context())
}

func (s *Service) actor(c fiber.Ctx) (ports.Actor, bool) {
	if s.Auth == nil {
		return ports.Actor{}, true
	}
	return s.Auth(c)
}

// HiddenError replaces the error text of a dead letter about a request the viewer may not see.
const HiddenError = "Hidden: this event concerns a request you cannot see."

// redactHidden blanks what identifies a request the viewer may not see (the stored event, the error text) in a dead
// letter, using the same rule as the request itself. Replay stays available: it needs no content. With no Vis wired
// nothing is filtered, which only unit tests do; platform.Start always wires it.
func (s *Service) redactHidden(ctx context.Context, viewerID string, r *Record) {
	if s.Vis == nil {
		return
	}
	var ev struct {
		Subject string `json:"subject"`
		Data    struct {
			RequestID string `json:"request_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(r.Event, &ev)
	rid := ev.Data.RequestID
	if rid == "" && validUUID(ev.Subject) {
		rid = ev.Subject
	}
	if rid == "" {
		return
	}
	if ok, err := s.Vis.CanSee(ctx, viewerID, rid); err != nil || !ok {
		r.Event, r.Error, r.ReplayError, r.Redacted = nil, HiddenError, nil, true
	}
}

func validUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}
