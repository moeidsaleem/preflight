package jobs

import (
	"github.com/gofiber/fiber/v3"
)

// Routes mounts the demo triggers (DEMO_MODE only; otherwise the routes answer 404):
//
//	POST /admin/jobs/renewals/run     {"within_days": 400}  create renewal drafts due within that many days
//	POST /admin/jobs/escalations/run                         run the reminder and escalation sweep now
func (s *Suite) Routes(r fiber.Router, admin fiber.Handler, demo bool) {
	guard := func(c fiber.Ctx) error {
		if !demo {
			return fiber.NewError(fiber.StatusNotFound, "not found")
		}
		return c.Next()
	}
	r.Post("/admin/jobs/renewals/run", admin, guard, func(c fiber.Ctx) error {
		var in struct {
			WithinDays int `json:"within_days"`
		}
		_ = c.Bind().JSON(&in)
		if in.WithinDays <= 0 {
			in.WithinDays = 30
		}
		ids, err := s.Renewer.RunWithin(c.Context(), in.WithinDays)
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"created": ids, "within_days": in.WithinDays})
	})
	r.Post("/admin/jobs/escalations/run", admin, guard, func(c fiber.Ctx) error {
		res, err := s.Escalator.Run(c.Context(), "")
		if err != nil {
			return err
		}
		return c.JSON(res)
	})
}
