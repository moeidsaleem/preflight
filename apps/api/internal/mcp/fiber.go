package mcp

import (
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
)

// Mount registers POST/GET/DELETE /mcp and the protected-resource metadata on a Fiber router.
// It is the single wiring line cmd/api needs: mcp.Mount(app, mcp.New(cfg)).
func Mount(r fiber.Router, s *Server) {
	r.All("/mcp", adaptor.HTTPHandler(s.Handler()))
	r.Get("/.well-known/oauth-protected-resource", adaptor.HTTPHandler(s.MetadataHandler()))
}
