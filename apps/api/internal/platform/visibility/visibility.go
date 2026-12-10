// Package visibility answers "may this user see this request", the rule SSE fan-out and read receipts
// enforce server-side (never trust the client to filter).
//
// Rules (spec): the requester and owner see their own; a manager sees the whole reporting line below them;
// a department head sees the department; COO, Finance and Admin see everything; Auditors see everything not sensitive.
// A sensitive request narrows to requester, owner, its approvers, Finance and the COO. Someone covering reads one only
// through the API, where the read is audited, so nothing is pushed to them from here.
package visibility

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cover"
)

type Checker struct{ Pool *pgxpool.Pool }

const canSeeSQL = `
WITH me AS (SELECT id, roles, active FROM users WHERE id = $1),
req AS (SELECT id, requester_id, owner_id, department_id, sensitive FROM requests WHERE id = $2)
SELECT me.active, me.active AND (
     req.requester_id = me.id OR req.owner_id = me.id
  OR EXISTS (SELECT 1 FROM approval_steps s WHERE s.request_id = req.id AND s.approver_id = me.id)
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
), req.sensitive FROM me, req`

// CanSee reports whether userID may see requestID. Unknown user or request means no. Someone covering sees an
// unrestricted request only while a step they may decide waits on it; a restricted one never from here, because the
// API, where each such read is audited, is the only way in.
func (c *Checker) CanSee(ctx context.Context, userID, requestID string) (bool, error) {
	var active, ok, sensitive bool
	err := c.Pool.QueryRow(ctx, canSeeSQL, userID, requestID).Scan(&active, &ok, &sensitive)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil || ok || !active || sensitive {
		return ok, err
	}
	hits, err := cover.Waiting(ctx, c.Pool, userID, requestID, time.Now())
	return len(hits) > 0, err
}
