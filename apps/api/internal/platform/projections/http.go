package projections

import (
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Routes mounts POST /admin/projections/rebuild (admin only). Body {"wipe_only": true} empties the table and stops (demo).
func Routes(r fiber.Router, pool *pgxpool.Pool, admin fiber.Handler) {
	r.Post("/admin/projections/rebuild", admin, func(c fiber.Ctx) error {
		var in struct {
			WipeOnly bool `json:"wipe_only"`
		}
		_ = c.Bind().JSON(&in)
		res, err := Rebuild(c.Context(), pool, in.WipeOnly)
		if err != nil {
			return err
		}
		return c.Status(fiber.StatusAccepted).JSON(res)
	})
}
