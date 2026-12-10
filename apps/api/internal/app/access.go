package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/access"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/delegation"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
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
  f.requester_id = $1::uuid OR f.owner_id = $1::uuid
  OR (f.status <> 'draft' AND (EXISTS (SELECT 1 FROM approval_steps s WHERE s.request_id = f.id AND (
        s.approver_id = $1::uuid OR s.escalated_to = $1::uuid
        OR EXISTS (SELECT 1 FROM delegations d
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
	s := access.Subject{RequesterID: r.RequesterID, OwnerID: r.OwnerID, Sensitive: r.Sensitive, Draft: r.Status == "draft", ManagerChain: snap.Chain(r.RequesterID)}
	if r.DepartmentID != "" {
		_ = a.Q(ctx).QueryRow(ctx, `SELECT COALESCE(head_user_id::text,'') FROM departments WHERE id=$1`, r.DepartmentID).Scan(&s.DeptHeadID)
	}
	rows, err := a.Q(ctx).Query(ctx, `
SELECT DISTINCT x FROM (
  SELECT approver_id::text x FROM approval_steps WHERE request_id=$1
  UNION SELECT escalated_to::text FROM approval_steps WHERE request_id=$1 AND escalated_to IS NOT NULL
  UNION SELECT d.delegate_id::text FROM delegations d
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

// loadDelegationsFor returns the delegations that name `delegate`.
func (a *App) loadDelegationsFor(ctx context.Context, delegateID string) ([]delegation.Delegation, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT id::text, delegator_id::text, delegate_id::text, starts_at, ends_at, revoked_at FROM delegations WHERE delegate_id=$1::uuid AND ends_at > $2::timestamptz - interval '1 day'`, delegateID, a.Clock.Now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []delegation.Delegation
	for rows.Next() {
		var d delegation.Delegation
		if err := rows.Scan(&d.ID, &d.DelegatorID, &d.DelegateID, &d.StartsAt, &d.EndsAt, &d.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// headOfFinance stands in where nobody else can: the Finance person who heads a department.
func headOfFinance(snap *Snapshot) (User, bool) { return snap.First("finance", "dept_head", "manager") }

// decisionFacts loads what domain/approval needs to say whether the actor may decide the step.
func (a *App) decisionFacts(ctx context.Context, actor User, step approval.StepRef, r reqRow, rev revRow, snap *Snapshot) (approval.Facts, error) {
	f := approval.Facts{AskerIDs: r.askers(), ActorID: actor.ID, Now: a.Clock.Now(), TotalUSDMinor: rev.TotalUSD}
	var err error
	if f.Delegations, err = a.loadDelegationsFor(ctx, actor.ID); err != nil {
		return f, err
	}
	if actor.ID == step.ApproverID {
		return f, nil
	}
	pol, err := a.currentPolicy(ctx) // who may decide is a question about today, not about the day of submission
	if err != nil {
		return f, err
	}
	f.CapUSDMinor = pol.Config.DelegateCapUSDMinor
	f.PaysActor = delegation.Pays(rev.Vendor, actor.Name, actor.Email)
	mine := snap.Chain(actor.ID)
	for _, asker := range f.AskerIDs {
		if asker != actor.ID && (slices.Contains(mine, asker) || slices.Contains(snap.Chain(asker), actor.ID)) {
			f.AskerInActorLine = true
		}
	}
	f.EscalationStands = actor.Has("coo") || slices.Contains(snap.Chain(step.ApproverID), actor.ID)
	hof, ok := headOfFinance(snap)
	f.ActorIsHeadOfFinance = ok && hof.ID == actor.ID
	f.ApproverIsCOO = snap.Users[step.ApproverID].Has("coo")
	err = a.Q(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM delegations WHERE delegator_id=$1::uuid AND revoked_at IS NULL AND starts_at<=$2 AND ends_at>$2)`, step.ApproverID, f.Now).Scan(&f.ApproverAway)
	return f, err
}

// coverRefusal says, to the person covering, why this one is not theirs to decide.
func coverRefusal(err error, f approval.Facts, approver string) (code, why string) {
	switch err {
	case approval.ErrPaysDelegate:
		return "delegate_pays_self", "This request pays you, so it waits for " + approver + "."
	case approval.ErrOwnLine:
		return "delegate_own_line", "This request is from your own reporting line, so it waits for " + approver + "."
	}
	why = fmt.Sprintf("Above the %s cover limit, so it waits for %s.", money.FormatWhole(money.USD(f.CapUSDMinor)), approver)
	if f.ApproverIsCOO {
		why = fmt.Sprintf("Above the %s cover limit: it waits for %s, or the Head of Finance decides.", money.FormatWhole(money.USD(f.CapUSDMinor)), approver)
	}
	return "delegate_over_cap", why
}

func likeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
