package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/access"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/delegation"
)

func viewerOf(u User) access.Viewer { return access.Viewer{ID: u.ID, Roles: u.Roles} }

// visibleSQL is the visibility rule as a WHERE fragment over request_facts f. $1 is the viewer, $2 the time.
// It mirrors domain/access.CanView; an integration test checks the two agree for every viewer and request in the seed.
func visibleSQL(v access.Viewer) string {
	finCoo := "false"
	if v.Has("finance") || v.Has("coo") {
		finCoo = "true"
	}
	broad := "false"
	if v.Has("admin") || v.Has("auditor") {
		broad = "true"
	}
	return fmt.Sprintf(`(
  f.requester_id = $1::uuid
  OR (f.status <> 'draft' AND (EXISTS (SELECT 1 FROM approval_steps s WHERE s.request_id = f.id AND (
        s.approver_id = $1::uuid OR s.escalated_to = $1::uuid
        OR EXISTS (SELECT 1 FROM delegations d JOIN delegation_allowed al ON al.delegator_id = d.delegator_id AND al.delegate_id = d.delegate_id
                    WHERE d.delegator_id = s.approver_id AND d.delegate_id = $1::uuid AND d.revoked_at IS NULL AND d.starts_at <= $2::timestamptz AND d.ends_at > $2::timestamptz)))
  OR %s
  OR (NOT f.sensitive AND (%s OR pf_in_chain(f.requester_id, $1::uuid)
        OR EXISTS (SELECT 1 FROM departments dp WHERE dp.id = f.department_id AND dp.head_user_id = $1::uuid)))
  ))
)`, finCoo, broad)
}

// canViewRequest answers for one request using the same rule.
func (a *App) canViewRequest(ctx context.Context, v User, id string) (bool, error) {
	var ok bool
	err := a.Q(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM request_facts f WHERE f.id = $3::uuid AND `+visibleSQL(viewerOf(v))+`)`, v.ID, a.Clock.Now(), id).Scan(&ok)
	return ok, err
}

// SubjectOf builds the domain Subject for tests and for audit redaction.
func (a *App) SubjectOf(ctx context.Context, snap *Snapshot, r reqRow) (access.Subject, error) {
	s := access.Subject{RequesterID: r.RequesterID, Sensitive: r.Sensitive, Draft: r.Status == "draft", ManagerChain: snap.Chain(r.RequesterID)}
	if r.DepartmentID != "" {
		_ = a.Q(ctx).QueryRow(ctx, `SELECT COALESCE(head_user_id::text,'') FROM departments WHERE id=$1`, r.DepartmentID).Scan(&s.DeptHeadID)
	}
	rows, err := a.Q(ctx).Query(ctx, `
SELECT DISTINCT x FROM (
  SELECT approver_id::text x FROM approval_steps WHERE request_id=$1
  UNION SELECT escalated_to::text FROM approval_steps WHERE request_id=$1 AND escalated_to IS NOT NULL
  UNION SELECT d.delegate_id::text FROM delegations d JOIN delegation_allowed al ON al.delegator_id=d.delegator_id AND al.delegate_id=d.delegate_id
     WHERE d.revoked_at IS NULL AND d.starts_at <= $2 AND d.ends_at > $2 AND d.delegator_id IN (SELECT approver_id FROM approval_steps WHERE request_id=$1)
) t`, r.ID, a.Clock.Now())
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return s, err
		}
		s.ApproverIDs = append(s.ApproverIDs, id)
	}
	return s, rows.Err()
}

type delegationSet struct {
	ds      []delegation.Delegation
	allowed map[[2]string]bool
}

func (d delegationSet) allow(delegator, delegate string) bool {
	return d.allowed[[2]string{delegator, delegate}]
}

// loadDelegations returns the delegations that name `delegate` and the allowlist.
func (a *App) loadDelegationsFor(ctx context.Context, delegateID string) (delegationSet, error) {
	set := delegationSet{allowed: map[[2]string]bool{}}
	rows, err := a.Q(ctx).Query(ctx, `SELECT id::text, delegator_id::text, delegate_id::text, starts_at, ends_at, revoked_at FROM delegations WHERE delegate_id=$1::uuid AND ends_at > $2::timestamptz - interval '1 day'`, delegateID, a.Clock.Now())
	if err != nil {
		return set, err
	}
	for rows.Next() {
		var d delegation.Delegation
		if err := rows.Scan(&d.ID, &d.DelegatorID, &d.DelegateID, &d.StartsAt, &d.EndsAt, &d.RevokedAt); err != nil {
			rows.Close()
			return set, err
		}
		set.ds = append(set.ds, d)
	}
	rows.Close()
	al, err := a.Q(ctx).Query(ctx, `SELECT delegator_id::text, delegate_id::text FROM delegation_allowed WHERE delegate_id=$1::uuid`, delegateID)
	if err != nil {
		return set, err
	}
	defer al.Close()
	for al.Next() {
		var x, y string
		if err := al.Scan(&x, &y); err != nil {
			return set, err
		}
		set.allowed[[2]string{x, y}] = true
	}
	return set, al.Err()
}

func likeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func nowTime(a *App) time.Time { return a.Clock.Now() }
