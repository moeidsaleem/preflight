package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// Daily caps on AI reads (docs/ai.md). A read is counted when it is about to call the provider: reads refused before
// that (feature off, unsupported file, answered from the extract cache) cost nothing and are not counted; a read that
// reached the provider and failed there is counted, because the call may have been billed.
//
// The count is committed on its own transaction, never the caller's: the HTTP idempotency layer rolls its transaction
// back on any 4xx/5xx, and that must neither hand reads back nor swallow the audit entry of a refusal.

type idemKeyCtx struct{}
type noCapsCtx struct{}

// ContextWithIdempotencyKey carries the request's Idempotency-Key so a retried read is counted once.
func ContextWithIdempotencyKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, idemKeyCtx{}, key)
}

// ContextWithoutAICaps exempts reads made under ctx. Only the demo seeder uses it: it is not a person reading.
func ContextWithoutAICaps(ctx context.Context) context.Context {
	return context.WithValue(ctx, noCapsCtx{}, true)
}

func utcDay(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func isAICap(err error) bool {
	var p *Problem
	return errors.As(err, &p) && p.Status == http.StatusTooManyRequests && p.Scope != ""
}

// reserveAIRead takes one slot from the person's cap and the global cap, atomically, or returns a 429 Problem.
func (a *App) reserveAIRead(ctx context.Context, actor User, fileSHA string) error {
	if ctx.Value(noCapsCtx{}) != nil {
		return nil
	}
	now := a.Clock.Now()
	day := utcDay(now)
	perUser, global := a.Cfg.AIReadCaps()

	tx, err := a.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if raw, _ := ctx.Value(idemKeyCtx{}).(string); raw != "" {
		if key, err := uuid.Parse(raw); err == nil {
			tag, err := tx.Exec(ctx, `INSERT INTO ai_read_events (actor_id, idem_key, sha256, day) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, actor.ID, key, fileSHA, day)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil // this very file under this very key was already counted: a retry is not a second read
			}
		}
	}
	for _, c := range []struct {
		scope, kind string
		limit       int
	}{{"user:" + actor.ID, "user", perUser}, {"global", "global", global}} {
		var n int
		err := tx.QueryRow(ctx, `
INSERT INTO ai_read_usage (scope, day, reads) VALUES ($1,$2,1)
ON CONFLICT (scope, day) DO UPDATE SET reads = ai_read_usage.reads + 1 WHERE ai_read_usage.reads < $3
RETURNING reads`, c.scope, day, c.limit).Scan(&n)
		if isNoRows(err) {
			_ = tx.Rollback(ctx)
			return a.capHit(ctx, actor, c.kind, c.limit, now, day)
		}
		if err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	a.Metrics.AIRead(ctx)
	return nil
}

// capHit records a refusal (counter, metric, and the audit entry for the first one of the day per person and scope)
// and returns the 429.
func (a *App) capHit(ctx context.Context, actor User, kind string, limit int, now, day time.Time) error {
	a.Metrics.AICapHit(ctx, kind)
	if err := a.recordCapHit(ctx, actor, kind, limit, day); err != nil {
		slog.Warn("could not record an AI cap refusal", "err", err, "scope", kind)
	}
	reset := day.AddDate(0, 0, 1)
	wait := int((reset.Sub(now) + time.Second - 1) / time.Second)
	in := humanWait(reset.Sub(now))
	p := &Problem{Status: http.StatusTooManyRequests, Title: "Daily AI reading limit reached", RetryAfter: wait, ResetsAt: reset.Format(time.RFC3339), Scope: kind, Limit: limit}
	if kind == "user" {
		p.Code = "ai_read_cap_user"
		p.Detail = fmt.Sprintf("You have used your %d AI readings for today. Reading starts again at 00:00 UTC, in %s. Until then, enter the details by hand.", limit, in)
	} else {
		p.Code = "ai_read_cap_global"
		p.Detail = fmt.Sprintf("Everyone together has used today's %d AI readings. Reading starts again at 00:00 UTC, in %s. Until then, enter the details by hand.", limit, in)
	}
	return p
}

func humanWait(d time.Duration) string {
	if d >= time.Hour {
		h := int(d.Round(time.Hour) / time.Hour)
		return fmt.Sprintf("about %d h", h)
	}
	m := int((d + time.Minute - 1) / time.Minute)
	if m < 1 {
		m = 1
	}
	return fmt.Sprintf("%d min", m)
}

func (a *App) recordCapHit(ctx context.Context, actor User, kind string, limit int, day time.Time) error {
	tx, err := a.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var hits int
	err = tx.QueryRow(ctx, `
INSERT INTO ai_read_cap_hits (actor_id, scope, day, hits) VALUES ($1,$2,$3,1)
ON CONFLICT (actor_id, scope, day) DO UPDATE SET hits = ai_read_cap_hits.hits + 1 RETURNING hits`, actor.ID, kind, day).Scan(&hits)
	if err != nil {
		return err
	}
	if hits == 1 {
		summary := fmt.Sprintf("%s reached their daily limit of %d AI readings", actor.Name, limit)
		if kind == "global" {
			summary = fmt.Sprintf("%s was turned away: the shared daily limit of %d AI readings is used up", actor.Name, limit)
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "ai.read_cap_hit", EntityType: "user", EntityID: actor.ID, Summary: summary,
			Data: map[string]any{"scope": kind, "limit": limit, "day": day.Format("2006-01-02")}}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
