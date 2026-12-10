// Package jobs holds the scheduled work: escalation ladder, renewal requests, delegation expiry,
// token cleanup and notification retry. Each is a plain struct with a Run method driven by a Clock,
// so timing is tested with a fake clock; river.go runs them as River periodic and delayed jobs.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cover"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
)

// SLA is the reminder and escalation timing, read from the policy version recorded on the request
// (config.reminder_hours, config.escalation_hours, config.coo_escalation_hours).
type SLA struct {
	ReminderHours, EscalationHours, COOHours int
}

// Unset marks an SLA value the policy does not define. Zero is a real value: zero hours means "immediately".
const Unset = -1

func (s SLA) withDefaults() SLA {
	if s.ReminderHours < 0 {
		s.ReminderHours = 24
	}
	if s.EscalationHours < 0 {
		s.EscalationHours = 48
	}
	if s.COOHours < 0 {
		s.COOHours = s.EscalationHours + 24
	}
	return s
}

// Escalator implements the ladder: level 1 reminds the approver, level 2 asks the approver's active
// delegate or manager, level 3 asks the COO. Each level fires once per step.
type Escalator struct {
	Pool    *pgxpool.Pool
	Clock   clock.Clock
	Events  ports.EventWriter
	Audit   ports.Auditor
	Metrics *telemetry.Metrics
	Log     *slog.Logger
}

type Result struct{ Reminded, Escalated, ToCOO int }

type pendingStep struct {
	StepID, RequestID, Kind, ApproverID, RequesterID, ManagerID string
	ActivatedAt                                                 time.Time
	Level                                                       int
	SLA                                                         SLA
}

const pendingSQL = `
SELECT s.id::text, s.request_id::text, s.kind, s.approver_id::text, r.requester_id::text, COALESCE(u.manager_id::text,''), s.activated_at,
       COALESCE((SELECT max(level) FROM step_escalations e WHERE e.step_id = s.id), 0),
       COALESCE((p.config->>'reminder_hours')::int, -1), COALESCE((p.config->>'escalation_hours')::int, -1), COALESCE((p.config->>'coo_escalation_hours')::int, -1)
FROM approval_steps s
JOIN requests r ON r.id = s.request_id
JOIN users u ON u.id = s.approver_id
LEFT JOIN policies p ON p.version = COALESCE(r.policy_version, (SELECT max(version) FROM policies))
WHERE s.status = 'pending' AND s.activated_at IS NOT NULL
  AND r.status IN ('submitted','in_review','revision_pending')
  AND ($1::uuid IS NULL OR s.id = $1::uuid)`

func (e *Escalator) now() time.Time {
	if e.Clock == nil {
		return time.Now().UTC()
	}
	return e.Clock.Now()
}

// Run processes every pending step (or just stepID when non-empty).
func (e *Escalator) Run(ctx context.Context, stepID string) (Result, error) {
	var arg any
	if stepID != "" {
		arg = stepID
	}
	rows, err := e.Pool.Query(ctx, pendingSQL, arg)
	if err != nil {
		return Result{}, err
	}
	var steps []pendingStep
	for rows.Next() {
		var s pendingStep
		if err := rows.Scan(&s.StepID, &s.RequestID, &s.Kind, &s.ApproverID, &s.RequesterID, &s.ManagerID, &s.ActivatedAt, &s.Level,
			&s.SLA.ReminderHours, &s.SLA.EscalationHours, &s.SLA.COOHours); err != nil {
			rows.Close()
			return Result{}, err
		}
		s.SLA = s.SLA.withDefaults()
		steps = append(steps, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Result{}, err
	}
	var res Result
	for _, s := range steps {
		r, err := e.process(ctx, s)
		if err != nil {
			return res, err
		}
		res.Reminded += r.Reminded
		res.Escalated += r.Escalated
		res.ToCOO += r.ToCOO
	}
	return res, nil
}

// levelDue is the instant a level falls due.
func levelDue(s pendingStep, level int) time.Time {
	t := ScheduleTimes(s.ActivatedAt, s.SLA)
	return t[level-1]
}

// catchUpGrace: a level that fell due longer ago than this, while a higher level is also due, is skipped
// silently (the job was down; nobody needs three emails at once).
const catchUpGrace = time.Hour

// process fires every level that is due, lowest first, one event per level. A zero-hour SLA therefore sends
// the reminder and the escalation in the same run, in order.
func (e *Escalator) process(ctx context.Context, s pendingStep) (Result, error) {
	var total Result
	for s.Level < 3 {
		now := e.now()
		next := s.Level + 1
		if now.Before(levelDue(s, next)) {
			break
		}
		silent := next < 3 && !now.Before(levelDue(s, next+1)) && now.Sub(levelDue(s, next)) > catchUpGrace
		r, err := e.fire(ctx, s, next, silent)
		if err != nil {
			return total, err
		}
		total.Reminded += r.Reminded
		total.Escalated += r.Escalated
		total.ToCOO += r.ToCOO
		s.Level = next
	}
	return total, nil
}

func (e *Escalator) fire(ctx context.Context, s pendingStep, level int, silent bool) (Result, error) {
	now := e.now()
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Lock the step and re-check it is still pending (a decision may have landed since the scan).
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM approval_steps WHERE id = $1 FOR UPDATE SKIP LOCKED`, s.StepID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Result{}, nil
		}
		return Result{}, err
	}
	if status != "pending" {
		return Result{}, nil
	}
	if silent {
		_, err := tx.Exec(ctx, `INSERT INTO step_escalations (step_id, level, at) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, s.StepID, level, now)
		if err != nil {
			return Result{}, err
		}
		return Result{}, tx.Commit(ctx)
	}
	var target string
	switch level {
	case 2:
		target, err = e.pickManagerOrDelegate(ctx, tx, s, now)
	case 3:
		target, err = e.pickCOO(ctx, tx, s)
	}
	if err != nil {
		return Result{}, err
	}
	var tgt any
	if target != "" {
		tgt = target
	}
	tag, err := tx.Exec(ctx, `INSERT INTO step_escalations (step_id, level, notified_user_id, at) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, s.StepID, level, tgt, now)
	if err != nil {
		return Result{}, err
	}
	if tag.RowsAffected() == 0 {
		return Result{}, nil // another worker did it
	}
	hours := int(now.Sub(s.ActivatedAt).Hours())
	stage, action := "reminder", "approval.reminded"
	if level >= 2 {
		stage, action = "escalation", "approval.escalated"
	}
	if level == 1 {
		_, err = tx.Exec(ctx, `UPDATE approval_steps SET reminded_at = $2, reminder_count = reminder_count + 1 WHERE id = $1`, s.StepID, now)
	} else if target != "" {
		_, err = tx.Exec(ctx, `UPDATE approval_steps SET escalated_at = $2, escalated_to = $3 WHERE id = $1`, s.StepID, now, target)
	} else {
		_, err = tx.Exec(ctx, `UPDATE approval_steps SET escalated_at = $2 WHERE id = $1`, s.StepID, now)
	}
	if err != nil {
		return Result{}, err
	}
	var rev struct{ ID, Hash, Number string }
	_ = tx.QueryRow(ctx, `SELECT s.revision_id::text, v.content_hash, r.number FROM approval_steps s JOIN request_revisions v ON v.id = s.revision_id JOIN requests r ON r.id = s.request_id WHERE s.id=$1`, s.StepID).Scan(&rev.ID, &rev.Hash, &rev.Number)
	payload := map[string]any{
		"request_id": s.RequestID, "number": rev.Number, "revision_id": rev.ID, "revision_hash": rev.Hash,
		"step_id": s.StepID, "kind": s.Kind, "approver_id": s.ApproverID, "stage": stage, "level": level,
		"hours_waiting": hours, "escalate_to": target,
	}
	if e.Events != nil {
		if err := e.Events.Write(ctx, tx, cloudevent.ApprovalOverdue, s.RequestID, payload); err != nil {
			return Result{}, err
		}
	}
	if e.Audit != nil {
		data := map[string]any{"step_id": s.StepID, "level": level, "hours_waiting": hours, "approver_id": s.ApproverID}
		if target != "" {
			data["escalated_to"] = target
		}
		if err := e.Audit.Append(ctx, tx, ports.AuditEntry{Summary: fmt.Sprintf("Approval %s after %d hours without a decision", map[string]string{"approval.reminded": "reminder sent", "approval.escalated": "escalated"}[action], hours), Action: action, EntityType: "approval_step", EntityID: s.StepID, RequestID: s.RequestID, Data: data}); err != nil {
			return Result{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	e.Metrics.Escalated(ctx, stage)
	switch level {
	case 1:
		return Result{Reminded: 1}, nil
	case 2:
		return Result{Escalated: 1}, nil
	}
	return Result{ToCOO: 1}, nil
}

// eligible rejects the people who must never be the escalation target of this step.
func eligible(s pendingStep, id string) bool {
	return id != "" && id != s.RequesterID && id != s.ApproverID
}

func (e *Escalator) active(ctx context.Context, tx pgx.Tx, id string) bool {
	var ok bool
	_ = tx.QueryRow(ctx, `SELECT active FROM users WHERE id = $1`, id).Scan(&ok)
	return ok
}

// pickManagerOrDelegate: the approver's active delegate first if they may decide it, else their manager; falls back
// to the COO.
func (e *Escalator) pickManagerOrDelegate(ctx context.Context, tx pgx.Tx, s pendingStep, now time.Time) (string, error) {
	rows, err := tx.Query(ctx, `SELECT delegate_id::text FROM delegations WHERE delegator_id = $1 AND revoked_at IS NULL AND starts_at <= $2 AND ends_at > $2 ORDER BY starts_at`, s.ApproverID, now)
	if err != nil {
		return "", err
	}
	var delegates []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return "", err
		}
		delegates = append(delegates, id)
	}
	rows.Close()
	for _, c := range delegates {
		if !eligible(s, c) || !e.active(ctx, tx, c) {
			continue
		}
		// the delegate only if they could actually decide it
		may, err := cover.MayDecide(ctx, tx, c, s.StepID, now)
		if err != nil {
			return "", err
		}
		if may {
			return c, nil
		}
	}
	if eligible(s, s.ManagerID) && e.active(ctx, tx, s.ManagerID) {
		return s.ManagerID, nil
	}
	return e.pickCOO(ctx, tx, s)
}

func (e *Escalator) pickCOO(ctx context.Context, tx pgx.Tx, s pendingStep) (string, error) {
	rows, err := tx.Query(ctx, `SELECT id::text FROM users WHERE active AND 'coo' = ANY(roles) ORDER BY display_name`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		if eligible(s, id) {
			return id, nil
		}
	}
	return "", rows.Err()
}

// ScheduleTimes returns the instants a step's reminder, escalation and COO escalation fall due, for delayed-job scheduling.
func ScheduleTimes(activated time.Time, sla SLA) [3]time.Time {
	sla = sla.withDefaults()
	return [3]time.Time{
		activated.Add(time.Duration(sla.ReminderHours) * time.Hour),
		activated.Add(time.Duration(sla.EscalationHours) * time.Hour),
		activated.Add(time.Duration(sla.COOHours) * time.Hour),
	}
}
