// Package app is the command and query layer: it loads facts, asks the domain packages what is allowed,
// writes state, audit and outbox rows in one transaction, and returns contract-shaped values.
package app

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/ai"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
)

type App struct {
	Pool  *pgxpool.Pool
	Clock clock.Clock
	Cfg   config.Config
	AI    *ai.Service // nil or disabled: extraction and matching are off, everything else works
	// Metrics is optional; nil turns the AI cap counters into no-ops.
	Metrics *telemetry.Metrics
}

func New(pool *pgxpool.Pool, cfg config.Config, clk clock.Clock) *App {
	if clk == nil {
		clk = clock.Real{}
	}
	return &App{Pool: pool, Clock: clk, Cfg: cfg}
}

type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type txKey struct{}

// WithTx runs fn in the transaction already on ctx (the HTTP idempotency middleware opens one so the
// idempotency row and the command commit together) or in a new one.
func (a *App) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return fn(ctx, tx)
	}
	tx, err := a.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	ctx = context.WithValue(ctx, txKey{}, tx)
	if err := fn(ctx, tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

// ContextWithTx lets the HTTP layer hand its transaction down.
func ContextWithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

// Q returns the transaction on ctx, or the pool for plain reads.
func (a *App) Q(ctx context.Context) Querier {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return tx
	}
	return a.Pool
}

// Problem is an RFC 9457 error with a stable code. The HTTP layer renders it as application/problem+json.
type Problem struct {
	Status int
	Code   string
	Title  string
	Detail string
	Fields []FieldError
	// Set on 429 responses for a daily cap: seconds until it resets (sent as Retry-After), when, which cap and its size.
	RetryAfter int
	ResetsAt   string
	Scope      string
	Limit      int
}

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (p *Problem) Error() string {
	if p.Detail != "" {
		return p.Code + ": " + p.Detail
	}
	return p.Code + ": " + p.Title
}

func problem(status int, code, title, detail string) *Problem {
	return &Problem{Status: status, Code: code, Title: title, Detail: detail}
}

func NotFound(what string) *Problem {
	return problem(http.StatusNotFound, "not_found", "Not found", what+" was not found")
}
func Forbidden(detail string) *Problem {
	return problem(http.StatusForbidden, "forbidden", "Not allowed", detail)
}
func Invalid(detail string, fields ...FieldError) *Problem {
	p := problem(http.StatusUnprocessableEntity, "validation", "Check the details", detail)
	p.Fields = fields
	return p
}
func Conflict(code, detail string) *Problem {
	return problem(http.StatusConflict, code, "Conflict", detail)
}
func Stale(code, detail string) *Problem {
	return problem(http.StatusPreconditionFailed, code, "This changed since you opened it", detail)
}
func Unprocessable(code, detail string) *Problem {
	return problem(http.StatusUnprocessableEntity, code, "Cannot do that", detail)
}

func AsProblem(err error) (*Problem, bool) {
	var p *Problem
	if errors.As(err, &p) {
		return p, true
	}
	return nil, false
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
