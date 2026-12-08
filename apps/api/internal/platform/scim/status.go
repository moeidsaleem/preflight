package scim

import (
	"time"

	"github.com/gofiber/fiber/v3"
)

// StatusRoute mounts GET /admin/scim-status (admin only): endpoint URL, user count and the recent operations.
func (s *Server) StatusRoute(r fiber.Router, admin fiber.Handler) {
	r.Get("/admin/scim-status", admin, func(c fiber.Ctx) error {
		ctx := c.Context()
		var total int
		var last *time.Time
		if err := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users), (SELECT max(ts) FROM scim_log)`).Scan(&total, &last); err != nil {
			return err
		}
		rows, err := s.Pool.Query(ctx, `SELECT ts, operation, resource, result, COALESCE(external_id,'') FROM scim_log ORDER BY ts DESC LIMIT 25`)
		if err != nil {
			return err
		}
		defer rows.Close()
		recent := []map[string]any{}
		for rows.Next() {
			var ts time.Time
			var op, res, result, ext string
			if err := rows.Scan(&ts, &op, &res, &result, &ext); err != nil {
				return err
			}
			recent = append(recent, map[string]any{"ts": ts, "operation": op, "resource": res, "result": result, "external_id": ext})
		}
		return c.JSON(fiber.Map{"base_url": s.BaseURL, "users_total": total, "last_sync_at": last, "recent": recent})
	})
}
