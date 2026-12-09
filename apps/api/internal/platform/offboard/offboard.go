// Package offboard implements the leaver rule: when someone is deprovisioned their pending approvals move
// to their manager (never to the requester), their open requests get an owner, delegations end, their
// reports move up, and every step is audited and announced.
package offboard

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

var ErrNoSuccessor = errors.New("no eligible successor: the leaver has no active manager and there is no active COO")

type Offboarder struct {
	Pool     *pgxpool.Pool
	Clock    clock.Clock
	Events   ports.EventWriter
	Audit    ports.Auditor
	Sessions ports.SessionRevoker
}

type Result struct {
	UserID       string
	SuccessorID  string
	HandedSteps  []cloudevent.Handover
	HandedReqs   int
	RevokedDeleg int
	ReportsMoved int
	AlreadyGone  bool
}

func (o *Offboarder) now() time.Time {
	if o.Clock == nil {
		return time.Now().UTC()
	}
	return o.Clock.Now()
}

func (o *Offboarder) audit(ctx context.Context, tx pgx.Tx, e ports.AuditEntry) error {
	if o.Audit == nil {
		return nil
	}
	return o.Audit.Append(ctx, tx, e)
}

// ancestors returns the leaver's managers, nearest first, active ones only.
func ancestors(ctx context.Context, tx pgx.Tx, userID string) ([]string, error) {
	rows, err := tx.Query(ctx, `
WITH RECURSIVE chain(id, depth) AS (
  SELECT manager_id, 1 FROM users WHERE id = $1 AND manager_id IS NOT NULL
  UNION ALL
  SELECT u.manager_id, c.depth + 1 FROM users u JOIN chain c ON u.id = c.id WHERE u.manager_id IS NOT NULL AND c.depth < 12)
SELECT c.id::text FROM chain c JOIN users u ON u.id = c.id WHERE u.active ORDER BY c.depth`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func coos(ctx context.Context, tx pgx.Tx, exclude string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT id::text FROM users WHERE active AND 'coo' = ANY(roles) AND id <> $1 ORDER BY display_name`, exclude)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Deprovision runs the leaver rule inside tx. The caller commits, then calls RevokeSessions.
func (o *Offboarder) Deprovision(ctx context.Context, tx pgx.Tx, userID string) (Result, error) {
	res := Result{UserID: userID}
	var active bool
	if err := tx.QueryRow(ctx, `SELECT active FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&active); err != nil {
		return res, fmt.Errorf("leaver %s: %w", userID, err)
	}
	if !active {
		res.AlreadyGone = true
		return res, nil
	}
	chain, err := ancestors(ctx, tx, userID)
	if err != nil {
		return res, err
	}
	fallback, err := coos(ctx, tx, userID)
	if err != nil {
		return res, err
	}
	candidates := append(append([]string{}, chain...), fallback...)
	if len(candidates) == 0 {
		return res, ErrNoSuccessor
	}
	res.SuccessorID = candidates[0]
	now := o.now()

	// 1. pending approvals move to the nearest manager who is not the requester of that request. Steps where the
	// leaver was only the escalation target are pointed at the next person up instead.
	rows, err := tx.Query(ctx, `
SELECT s.id::text, s.request_id::text, r.requester_id::text, s.revision_id::text, s.seq, s.approver_id = $1 AS is_approver
FROM approval_steps s JOIN requests r ON r.id = s.request_id
WHERE (s.approver_id = $1 OR s.escalated_to = $1) AND s.status IN ('pending','waiting') AND r.status IN ('submitted','in_review','revision_pending')
ORDER BY s.request_id, s.seq FOR UPDATE OF s`, userID)
	if err != nil {
		return res, err
	}
	type st struct {
		step, req, requester, rev string
		seq                       int
		approver                  bool
	}
	var steps []st
	for rows.Next() {
		var x st
		if err := rows.Scan(&x.step, &x.req, &x.requester, &x.rev, &x.seq, &x.approver); err != nil {
			rows.Close()
			return res, err
		}
		steps = append(steps, x)
	}
	rows.Close()
	for _, x := range steps {
		var to string
		for _, c := range candidates {
			if c != x.requester {
				to = c
				break
			}
		}
		if to == "" {
			return res, fmt.Errorf("%w (step %s)", ErrNoSuccessor, x.step)
		}
		if !x.approver {
			if _, err := tx.Exec(ctx, `UPDATE approval_steps SET escalated_to = CASE WHEN approver_id = $2 THEN NULL ELSE $2 END WHERE id = $1`, x.step, to); err != nil {
				return res, err
			}
			if err := o.audit(ctx, tx, ports.AuditEntry{Summary: "Escalation target left; the escalation now goes to their manager", Action: "approval.escalation_handed_over", EntityType: "approval_step", EntityID: x.step, RequestID: x.req,
				Data: map[string]any{"from": userID, "to": to, "reason": "leaver"}}); err != nil {
				return res, err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET approver_id = $2, escalated_to = CASE WHEN escalated_to = $2 THEN NULL ELSE escalated_to END WHERE id = $1`, x.step, to); err != nil {
			return res, err
		}
		res.HandedSteps = append(res.HandedSteps, cloudevent.Handover{StepID: x.step, RequestID: x.req, NewApproverID: to})
		if err := o.audit(ctx, tx, ports.AuditEntry{Summary: "Pending approval handed to the leaver's manager", Action: "approval.handed_over", EntityType: "approval_step", EntityID: x.step, RequestID: x.req,
			Data: map[string]any{"from": userID, "to": to, "reason": "leaver"}}); err != nil {
			return res, err
		}
		if err := o.mergeIfDouble(ctx, tx, x.step, x.rev, x.seq, to, x.req); err != nil {
			return res, err
		}
	}

	// 2. open requests the leaver owns get a new owner (the requester of record does not change).
	rrows, err := tx.Query(ctx, `
SELECT id::text FROM requests WHERE owner_id = $1 AND status IN ('draft','submitted','in_review','changes_requested','approved','revision_pending','invoiced') FOR UPDATE`, userID)
	if err != nil {
		return res, err
	}
	var reqs []string
	for rrows.Next() {
		var id string
		if err := rrows.Scan(&id); err != nil {
			rrows.Close()
			return res, err
		}
		reqs = append(reqs, id)
	}
	rrows.Close()
	for _, id := range reqs {
		if _, err := tx.Exec(ctx, `UPDATE requests SET owner_id = $2, updated_at = $3, version = version + 1 WHERE id = $1`, id, res.SuccessorID, now); err != nil {
			return res, err
		}
		if err := o.audit(ctx, tx, ports.AuditEntry{Summary: "Open request given a new owner after the owner left", Action: "request.owner_changed", EntityType: "request", EntityID: id, RequestID: id,
			Data: map[string]any{"from": userID, "to": res.SuccessorID, "reason": "leaver"}}); err != nil {
			return res, err
		}
	}
	res.HandedReqs = len(reqs)

	// the new owner stands in the requester's place, so they cannot also be the approver on those requests:
	// open steps naming them move up the chain.
	for _, id := range reqs {
		orows, err := tx.Query(ctx, `
SELECT s.id::text, s.revision_id::text, s.seq, r.requester_id::text FROM approval_steps s JOIN requests r ON r.id = s.request_id
WHERE s.request_id = $1 AND s.approver_id = $2 AND s.status IN ('pending','waiting') ORDER BY s.seq FOR UPDATE OF s`, id, res.SuccessorID)
		if err != nil {
			return res, err
		}
		type ost struct {
			step, rev, requester string
			seq                  int
		}
		var owned []ost
		for orows.Next() {
			var x ost
			if err := orows.Scan(&x.step, &x.rev, &x.seq, &x.requester); err != nil {
				orows.Close()
				return res, err
			}
			owned = append(owned, x)
		}
		orows.Close()
		for _, x := range owned {
			var to string
			for _, c := range candidates {
				if c != res.SuccessorID && c != x.requester {
					to = c
					break
				}
			}
			if to == "" {
				return res, fmt.Errorf("%w (step %s)", ErrNoSuccessor, x.step)
			}
			if _, err := tx.Exec(ctx, `UPDATE approval_steps SET approver_id = $2 WHERE id = $1`, x.step, to); err != nil {
				return res, err
			}
			res.HandedSteps = append(res.HandedSteps, cloudevent.Handover{StepID: x.step, RequestID: id, NewApproverID: to})
			if err := o.audit(ctx, tx, ports.AuditEntry{Summary: "Approval moved up because its approver became the owner of the request", Action: "approval.moved_off_owner", EntityType: "approval_step", EntityID: x.step, RequestID: id,
				Data: map[string]any{"from": res.SuccessorID, "to": to, "reason": "owner_conflict"}}); err != nil {
				return res, err
			}
			if err := o.mergeIfDouble(ctx, tx, x.step, x.rev, x.seq, to, id); err != nil {
				return res, err
			}
		}
	}

	// 3. delegations in either direction end now; the allowed-delegate list drops the leaver.
	drows, err := tx.Query(ctx, `UPDATE delegations SET revoked_at = $2 WHERE revoked_at IS NULL AND (delegator_id = $1 OR delegate_id = $1) RETURNING id::text`, userID, now)
	if err != nil {
		return res, err
	}
	var dids []string
	for drows.Next() {
		var id string
		if err := drows.Scan(&id); err != nil {
			drows.Close()
			return res, err
		}
		dids = append(dids, id)
	}
	drows.Close()
	for _, id := range dids {
		if err := o.audit(ctx, tx, ports.AuditEntry{Summary: "Delegation ended because a party left", Action: "delegation.revoked", EntityType: "delegation", EntityID: id, Data: map[string]any{"reason": "leaver", "user": userID}}); err != nil {
			return res, err
		}
	}
	res.RevokedDeleg = len(dids)
	if _, err := tx.Exec(ctx, `DELETE FROM delegation_allowed WHERE delegator_id = $1 OR delegate_id = $1`, userID); err != nil {
		return res, err
	}

	// 4. the org chart closes up: reports and department headship move to the successor.
	tag, err := tx.Exec(ctx, `UPDATE users SET manager_id = $2, updated_at = $3 WHERE manager_id = $1 AND id <> $2`, userID, res.SuccessorID, now)
	if err != nil {
		return res, err
	}
	res.ReportsMoved = int(tag.RowsAffected())
	if _, err := tx.Exec(ctx, `UPDATE users SET manager_id = NULL WHERE id = $1 AND manager_id = $2`, res.SuccessorID, userID); err != nil {
		return res, err
	}
	if _, err := tx.Exec(ctx, `UPDATE departments SET head_user_id = $2 WHERE head_user_id = $1`, userID, res.SuccessorID); err != nil {
		return res, err
	}

	// 5. the account itself.
	if _, err := tx.Exec(ctx, `UPDATE users SET active = false, deprovisioned_at = $2, updated_at = $2 WHERE id = $1`, userID, now); err != nil {
		return res, err
	}
	if err := o.audit(ctx, tx, ports.AuditEntry{Summary: "Account deprovisioned, approvals and requests handed over", Action: "user.deprovisioned", EntityType: "user", EntityID: userID,
		Data: map[string]any{"handed_over_steps": len(res.HandedSteps), "handed_over_requests": res.HandedReqs, "new_owner": res.SuccessorID, "reports_moved": res.ReportsMoved, "delegations_ended": res.RevokedDeleg}}); err != nil {
		return res, err
	}
	if o.Events != nil {
		if err := o.Events.Write(ctx, tx, cloudevent.UserDeprovisioned, userID, cloudevent.UserPayload{
			UserID: userID, NewOwnerID: res.SuccessorID, HandedSteps: len(res.HandedSteps), HandedReqs: res.HandedReqs, Handovers: res.HandedSteps}); err != nil {
			return res, err
		}
	}
	return res, nil
}

// RevokeSessions ends the leaver's sessions after the transaction commits.
func (o *Offboarder) RevokeSessions(ctx context.Context, userID string) error {
	if o.Sessions == nil {
		return nil
	}
	return o.Sessions.RevokeAll(ctx, userID)
}

// mergeIfDouble covers the case where the new approver already holds another open step on the same revision: one
// approval covers both, as routing does, so they are never asked twice.
func (o *Offboarder) mergeIfDouble(ctx context.Context, tx pgx.Tx, step, rev string, seq int, to, reqID string) error {
	var otherID string
	var otherSeq int
	err := tx.QueryRow(ctx, `SELECT id::text, seq FROM approval_steps WHERE revision_id = $1 AND approver_id = $2 AND id <> $3 AND status IN ('pending','waiting') ORDER BY seq LIMIT 1`, rev, to, step).Scan(&otherID, &otherSeq)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	first, second, firstSeq := step, otherID, seq
	if otherSeq < seq {
		first, second, firstSeq = otherID, step, otherSeq
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status = 'skipped', skip_reason = $2 WHERE id = $1`, second, fmt.Sprintf("Already approves step %d", firstSeq)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_steps SET covers_step_ids = array_append(covers_step_ids, $2::uuid) WHERE id = $1`, first, second); err != nil {
		return err
	}
	return o.audit(ctx, tx, ports.AuditEntry{Summary: "Handed-over approval merged with the new approver's own step so they are not asked twice", Action: "approval.merged", EntityType: "approval_step", EntityID: second, RequestID: reqID,
		Data: map[string]any{"covered_by": first, "reason": "leaver"}})
}
