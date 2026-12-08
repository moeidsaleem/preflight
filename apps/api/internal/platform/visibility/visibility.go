// Package visibility answers "may this user see this request", the rule SSE fan-out and read receipts
// enforce server-side (never trust the client to filter).
//
// Rules (spec): the requester and owner see their own; a manager sees the whole reporting line below them;
// a department head sees the department; COO, Finance and Admin see everything; Auditors see everything not sensitive.
// A sensitive request narrows to requester, owner, its approvers (and their active delegates), Finance and the COO.
package visibility

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Checker struct{ Pool *pgxpool.Pool }

const canSeeSQL = `
WITH me AS (SELECT id, roles, active FROM users WHERE id = $1),
req AS (SELECT id, requester_id, owner_id, department_id, sensitive FROM requests WHERE id = $2)
SELECT me.active AND (
     req.requester_id = me.id OR req.owner_id = me.id
  OR EXISTS (SELECT 1 FROM approval_steps s WHERE s.request_id = req.id
             AND (s.approver_id = me.id OR s.decided_by = me.id OR s.on_behalf_of = me.id OR s.escalated_to = me.id))
  OR EXISTS (SELECT 1 FROM approval_steps s JOIN delegations d ON d.delegator_id = s.approver_id
             WHERE s.request_id = req.id AND d.delegate_id = me.id AND d.revoked_at IS NULL AND now() BETWEEN d.starts_at AND d.ends_at)
  OR 'finance' = ANY(me.roles) OR 'coo' = ANY(me.roles)
  OR (NOT req.sensitive AND (
        'admin' = ANY(me.roles) OR 'auditor' = ANY(me.roles)
     OR EXISTS (SELECT 1 FROM departments d WHERE d.id = req.department_id AND d.head_user_id = me.id)
     OR EXISTS (WITH RECURSIVE chain(id, depth) AS (
                  SELECT manager_id, 1 FROM users WHERE id = req.requester_id AND manager_id IS NOT NULL
                  UNION ALL
                  SELECT u.manager_id, c.depth + 1 FROM users u JOIN chain c ON u.id = c.id WHERE u.manager_id IS NOT NULL AND c.depth < 12)
                SELECT 1 FROM chain WHERE id = me.id)
  ))
) FROM me, req`

// CanSee reports whether userID may see requestID. Unknown user or request means no.
func (c *Checker) CanSee(ctx context.Context, userID, requestID string) (bool, error) {
	var ok bool
	err := c.Pool.QueryRow(ctx, canSeeSQL, userID, requestID).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return ok, err
}
