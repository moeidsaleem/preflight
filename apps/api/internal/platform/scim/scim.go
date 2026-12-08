// Package scim is the SCIM 2.0 (RFC 7643/7644) server Orvane's IdP uses for joiners, movers and leavers.
// Bearer-token auth, Users and Groups (Groups map to departments), PATCH, filter eq, upsert by externalId.
package scim

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/offboard"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

const (
	SchemaUser       = "urn:ietf:params:scim:schemas:core:2.0:User"
	SchemaGroup      = "urn:ietf:params:scim:schemas:core:2.0:Group"
	SchemaEnterprise = "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"
	SchemaPreflight  = "urn:orvane:preflight:scim:1.0:User"
	SchemaList       = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	SchemaError      = "urn:ietf:params:scim:api:messages:2.0:Error"
	SchemaPatch      = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	ContentType      = "application/scim+json"
)

var knownRoles = map[string]bool{"requester": true, "manager": true, "dept_head": true, "it_approver": true, "coo": true, "finance": true, "admin": true, "auditor": true}

// Server is the SCIM service. Mount it with Routes.
type Server struct {
	Pool     *pgxpool.Pool
	Token    string // bearer secret; empty disables SCIM (503)
	BaseURL  string // https://preflight.atrix.dev/scim/v2 (for meta.location)
	Clock    clock.Clock
	Events   ports.EventWriter
	Audit    ports.Auditor
	Offboard *offboard.Offboarder
	Log      *slog.Logger
}

type scimError struct {
	Status   int
	ScimType string
	Detail   string
}

func (e *scimError) Error() string { return e.Detail }

func errBad(t, d string, a ...any) *scimError {
	return &scimError{400, t, fmt.Sprintf(d, a...)}
}
func errNotFound(res, id string) *scimError {
	return &scimError{404, "", fmt.Sprintf("%s %s not found", res, id)}
}

func (s *Server) now() time.Time {
	if s.Clock == nil {
		return time.Now().UTC()
	}
	return s.Clock.Now()
}

func (s *Server) logger() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func (s *Server) loc(kind, id string) string {
	return strings.TrimRight(s.BaseURL, "/") + "/" + kind + "/" + id
}

func send(c fiber.Ctx, status int, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.Set("Content-Type", ContentType)
	return c.Status(status).Send(b)
}

func (s *Server) fail(c fiber.Ctx, err error) error {
	var se *scimError
	if !errors.As(err, &se) {
		s.logger().ErrorContext(c.Context(), "scim internal error", "err", err.Error())
		se = &scimError{500, "", "internal error"}
	}
	body := map[string]any{"schemas": []string{SchemaError}, "status": fmt.Sprint(se.Status), "detail": se.Detail}
	if se.ScimType != "" {
		body["scimType"] = se.ScimType
	}
	return send(c, se.Status, body)
}

func (s *Server) auth(c fiber.Ctx) error {
	if s.Token == "" {
		return s.fail(c, &scimError{503, "", "SCIM is not enabled on this server"})
	}
	h := c.Get("Authorization")
	tok, ok := strings.CutPrefix(h, "Bearer ")
	if !ok || subtle.ConstantTimeCompare([]byte(tok), []byte(s.Token)) != 1 {
		c.Set("WWW-Authenticate", `Bearer realm="preflight-scim"`)
		return s.fail(c, &scimError{401, "", "invalid or missing bearer token"})
	}
	return c.Next()
}

// Routes mounts /scim/v2 on r.
func (s *Server) Routes(r fiber.Router) {
	g := r.Group("/scim/v2", s.auth)
	g.Get("/ServiceProviderConfig", s.serviceProviderConfig)
	g.Get("/Schemas", s.schemas)
	g.Get("/Schemas/:id", s.schemaByID)
	g.Get("/ResourceTypes", s.resourceTypes)
	g.Get("/ResourceTypes/:id", s.resourceTypeByID)

	g.Get("/Users", s.listUsers)
	g.Post("/Users", s.createUser)
	g.Get("/Users/:id", s.getUser)
	g.Put("/Users/:id", s.replaceUser)
	g.Patch("/Users/:id", s.patchUser)
	g.Delete("/Users/:id", s.deleteUser)

	g.Get("/Groups", s.listGroups)
	g.Post("/Groups", s.createGroup)
	g.Get("/Groups/:id", s.getGroup)
	g.Put("/Groups/:id", s.replaceGroup)
	g.Patch("/Groups/:id", s.patchGroup)
	g.Delete("/Groups/:id", s.deleteGroup)
}

// logOp writes the scim_log row the admin SCIM status screen shows.
func (s *Server) logOp(ctx context.Context, op, resource, externalID, result string, detail any) {
	d, _ := json.Marshal(detail)
	if _, err := s.Pool.Exec(context.WithoutCancel(ctx), `INSERT INTO scim_log (operation, resource, external_id, result, detail) VALUES ($1,$2,NULLIF($3,''),$4,$5)`, op, resource, externalID, result, d); err != nil {
		s.logger().Warn("scim_log write failed", "err", err.Error())
	}
}

func (s *Server) tx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Server) auditEntry(ctx context.Context, tx pgx.Tx, e ports.AuditEntry) error {
	if s.Audit == nil {
		return nil
	}
	e.ActorRole = "scim"
	return s.Audit.Append(ctx, tx, e)
}

func (s *Server) event(ctx context.Context, tx pgx.Tx, typ, subject string, data any) error {
	if s.Events == nil {
		return nil
	}
	return s.Events.Write(ctx, tx, typ, subject, data)
}

var _ = cloudevent.UserProvisioned
