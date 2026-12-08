package deadletter

import (
	"errors"

	"github.com/gofiber/fiber/v3"
)

// Routes mounts the admin endpoints. admin must already enforce the admin role.
func (s *Service) Routes(r fiber.Router, admin fiber.Handler) {
	r.Get("/admin/dead-letters", admin, func(c fiber.Ctx) error {
		recs, err := s.Store.List(c.Context(), c.Query("include_replayed") == "true", 200)
		if err != nil {
			return err
		}
		for i := range recs {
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
		return c.JSON(rec)
	})
	r.Post("/admin/dead-letters/:id/replay", admin, func(c fiber.Ctx) error {
		err := s.Replay(c.Context(), c.Params("id"))
		switch {
		case errors.Is(err, ErrNotFound):
			return fiber.NewError(fiber.StatusNotFound, "dead letter not found")
		case err != nil:
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"status": "failed", "error": err.Error()})
		}
		return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"status": "replayed"})
	})
}
