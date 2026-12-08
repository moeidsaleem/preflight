// Package ports holds the small interfaces the platform needs from the core lane, so platform code
// never imports core packages (and core never imports platform internals).
package ports

import (
	"context"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
)

// Actor is the authenticated caller.
type Actor struct {
	ID    string
	Roles []string
}

func (a Actor) Has(role string) bool {
	for _, r := range a.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// Auth resolves the caller from a Fiber context (session cookie or bearer), as the core lane does.
type Auth func(c fiber.Ctx) (Actor, bool)

// AuditEntry is what platform actions write to the hash-chained audit log.
type AuditEntry struct {
	ActorID    string // empty = system
	ActorRole  string
	OnBehalfOf string
	Summary    string // one human sentence for the audit screen
	Action     string // e.g. approval.escalated, user.deprovisioned
	EntityType string
	EntityID   string
	RequestID  string
	Data       map[string]any
}

// Auditor appends to audit_log inside the caller's transaction (the core lane owns the hash chain).
type Auditor interface {
	Append(ctx context.Context, tx pgx.Tx, e AuditEntry) error
}

// AuditFunc adapts a function (the core lane's App.Audit) to Auditor.
type AuditFunc func(ctx context.Context, tx pgx.Tx, e AuditEntry) error

func (f AuditFunc) Append(ctx context.Context, tx pgx.Tx, e AuditEntry) error { return f(ctx, tx, e) }

// SessionRevoker ends every session of a user (leaver). Core's auth also rejects inactive users on every request.
type SessionRevoker interface {
	RevokeAll(ctx context.Context, userID string) error
}

// EventWriter writes a domain event to the outbox in tx.
type EventWriter interface {
	Write(ctx context.Context, tx pgx.Tx, typ, subject string, data any) error
}
