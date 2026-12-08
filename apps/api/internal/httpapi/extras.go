package httpapi

import (
	"context"

	"github.com/gofiber/fiber/v3"
)

// Extras mounts the lanes that live outside the core routes (notifications, dead letters, SCIM, MCP, SSE).
// It is filled in cmd/api wiring; kept separate so core compiles and tests without the platform lane.
func (s *Server) Extras(ctx context.Context, f *fiber.App) {
	for _, m := range s.Mounts {
		m(ctx, f)
	}
}
