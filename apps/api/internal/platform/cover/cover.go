// Package cover loads the facts behind "may this person decide this step in someone else's place" and applies
// domain/approval.CanDecide to them. The API, the reminder ladder, notifications and visibility all ask here, so
// nobody is shown, sent or handed a step they would be refused.
package cover

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/delegation"
)

// Querier is a pool or a transaction.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// HeadOfFinance is the one Finance person who stands in where nobody else can: preferably one who heads a department
// and manages people. Empty when there is none.
func HeadOfFinance(ctx context.Context, q Querier) (string, error) {
	var id string
	err := q.QueryRow(ctx, `SELECT id::text FROM users WHERE active AND 'finance' = ANY(roles)
ORDER BY ('dept_head' = ANY(roles))::int + ('manager' = ANY(roles))::int DESC, email COLLATE "C" LIMIT 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// Facts loads the step and everything CanDecide needs to judge the actor against it.
func Facts(ctx context.Context, q Querier, actorID, stepID string, now time.Time) (approval.StepRef, approval.Facts, error) {
	f := approval.Facts{ActorID: actorID, Now: now}
	var step approval.StepRef
	var kind, status, requester, owner, vendor, name, email string
	err := q.QueryRow(ctx, `
SELECT s.id::text, s.seq, s.kind, s.approver_id::text, s.status, COALESCE(s.escalated_to::text,''),
  r.requester_id::text, r.owner_id::text, v.total_usd_minor, v.vendor, a.display_name, a.email,
  'coo' = ANY(ap.roles),
  'coo' = ANY(a.roles) OR pf_in_chain(s.approver_id, a.id),
  (r.requester_id <> a.id AND (pf_in_chain(r.requester_id, a.id) OR pf_in_chain(a.id, r.requester_id)))
    OR (r.owner_id <> a.id AND (pf_in_chain(r.owner_id, a.id) OR pf_in_chain(a.id, r.owner_id))),
  EXISTS (SELECT 1 FROM delegations w WHERE w.delegator_id = s.approver_id AND w.revoked_at IS NULL AND w.starts_at <= $3 AND w.ends_at > $3),
  COALESCE((SELECT (config->>'delegate_cap_usd_minor')::bigint FROM policies WHERE effective_from <= $3 ORDER BY version DESC LIMIT 1), 0)
FROM approval_steps s
JOIN requests r ON r.id = s.request_id
JOIN request_revisions v ON v.id = s.revision_id
JOIN users ap ON ap.id = s.approver_id
JOIN users a ON a.id = $1
WHERE s.id = $2`, actorID, stepID, now).Scan(&step.ID, &step.Seq, &kind, &step.ApproverID, &status, &step.EscalatedToID,
		&requester, &owner, &f.TotalUSDMinor, &vendor, &name, &email,
		&f.ApproverIsCOO, &f.EscalationStands, &f.AskerInActorLine, &f.ApproverAway, &f.CapUSDMinor)
	if err != nil {
		return step, f, err
	}
	step.Kind, step.Status = approval.Kind(kind), approval.StepStatus(status)
	f.AskerIDs = []string{requester, owner}
	f.PaysActor = delegation.Pays(vendor, name, email)
	hof, err := HeadOfFinance(ctx, q)
	if err != nil {
		return step, f, err
	}
	f.ActorIsHeadOfFinance = hof == actorID
	rows, err := q.Query(ctx, `SELECT id::text, delegator_id::text, delegate_id::text, starts_at, ends_at, revoked_at FROM delegations WHERE delegate_id = $1 AND ends_at > $2`, actorID, now)
	if err != nil {
		return step, f, err
	}
	defer rows.Close()
	for rows.Next() {
		var d delegation.Delegation
		if err := rows.Scan(&d.ID, &d.DelegatorID, &d.DelegateID, &d.StartsAt, &d.EndsAt, &d.RevokedAt); err != nil {
			return step, f, err
		}
		f.Delegations = append(f.Delegations, d)
	}
	return step, f, rows.Err()
}

// MayDecide says whether the actor could decide the step right now.
func MayDecide(ctx context.Context, q Querier, actorID, stepID string, now time.Time) (bool, error) {
	step, f, err := Facts(ctx, q, actorID, stepID, now)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = approval.CanDecide(step, f)
	return err == nil, nil
}

// Hit is a step the actor may decide in someone else's place.
type Hit struct {
	RequestID, Number, StepID, ForID string
}

// Waiting lists the steps waiting on someone else that the actor may decide now: through a delegation whose window is
// open, through an escalation, or as Head of Finance above the cover limit. Anything the actor is barred from is left
// out. This is all that cover lets them read. requestID narrows to one request; empty means every request.
func Waiting(ctx context.Context, q Querier, actorID, requestID string, now time.Time) ([]Hit, error) {
	hof, err := HeadOfFinance(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
SELECT r.id::text, r.number, s.id::text, s.approver_id::text
FROM approval_steps s JOIN requests r ON r.id = s.request_id AND r.current_revision_id = s.revision_id
WHERE s.status = 'pending' AND r.status IN ('submitted','in_review') AND s.approver_id <> $1::uuid
  AND ($3 = '' OR r.id = NULLIF($3,'')::uuid)
  AND (s.escalated_to = $1::uuid
    OR EXISTS (SELECT 1 FROM delegations d WHERE d.delegator_id = s.approver_id AND d.revoked_at IS NULL AND d.starts_at <= $2 AND d.ends_at > $2
               AND (d.delegate_id = $1::uuid OR ($4 AND EXISTS (SELECT 1 FROM users u WHERE u.id = s.approver_id AND 'coo' = ANY(u.roles))))))
ORDER BY s.activated_at NULLS LAST, s.seq`, actorID, now, requestID, hof == actorID)
	if err != nil {
		return nil, err
	}
	var all []Hit
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.RequestID, &h.Number, &h.StepID, &h.ForID); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []Hit
	for _, h := range all {
		ok, err := MayDecide(ctx, q, actorID, h.StepID, now)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, h)
		}
	}
	return out, nil
}
