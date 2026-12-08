package server

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type BuildInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	BuiltAt string `json:"built_at"`
	AI      bool   `json:"ai_enabled"`
	Bus     string `json:"bus"`
}

// RegisterHealth mounts /livez, /readyz and /version at the root and under /api/v1.
func RegisterHealth(r fiber.Router, db Pinger, info BuildInfo) {
	r.Get("/livez", func(c fiber.Ctx) error { return c.JSON(fiber.Map{"status": "ok"}) })
	r.Get("/readyz", func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), 2*time.Second)
		defer cancel()
		checks := fiber.Map{}
		ok := true
		if db != nil {
			if err := db.Ping(ctx); err != nil {
				checks["database"] = "down"
				ok = false
			} else {
				checks["database"] = "ok"
			}
		}
		if !ok {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"status": "not_ready", "checks": checks})
		}
		return c.JSON(fiber.Map{"status": "ready", "checks": checks})
	})
	r.Get("/version", func(c fiber.Ctx) error { return c.JSON(info) })
}
