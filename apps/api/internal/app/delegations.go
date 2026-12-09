package app

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/delegation"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

type Delegation struct {
	ID        string     `json:"id"`
	Delegator UserRef    `json:"delegator"`
	Delegate  UserRef    `json:"delegate"`
	StartsAt  time.Time  `json:"starts_at"`
	EndsAt    time.Time  `json:"ends_at"`
	Reason    string     `json:"reason"`
	RevokedAt *time.Time `json:"revoked_at"`
	State     string     `json:"state"`
}

type DelegationInput struct {
	DelegatorID string    `json:"delegator_id"`
	DelegateID  string    `json:"delegate_id"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	Reason      string    `json:"reason"`
}

const maxDelegation = 90 * 24 * time.Hour

func (a *App) holdsApprovalRole(ctx context.Context, userID string) bool {
	u, err := a.UserByID(ctx, userID)
	if err != nil {
		return false
	}
	for _, r := range []string{"manager", "dept_head", "coo", "it_approver", "finance"} {
		if u.Has(r) {
			return true
		}
	}
	return false
}

func (a *App) isAllowed(ctx context.Context, delegator, delegate string) bool {
	var ok bool
	_ = a.Q(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM delegation_allowed WHERE delegator_id=$1::uuid AND delegate_id=$2::uuid)`, delegator, delegate).Scan(&ok)
	return ok
}

// CreateDelegation: "when I'm away it can't all just stop. Someone needs to, but not just anyone."
func (a *App) CreateDelegation(ctx context.Context, actor User, in DelegationInput) (Delegation, error) {
	delegator := actor.ID
	if in.DelegatorID != "" && in.DelegatorID != actor.ID {
		if !actor.Has("admin") {
			return Delegation{}, Forbidden("Only an administrator can set up cover for someone else")
		}
		if !validUUID(in.DelegatorID) {
			return Delegation{}, Invalid("Choose who is away", FieldError{"delegator_id", "Choose who is away"})
		}
		delegator = in.DelegatorID
	}
	if !validUUID(in.DelegateID) {
		return Delegation{}, Invalid("Choose who covers", FieldError{"delegate_id", "Choose who covers"})
	}
	var id string
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		du, err := a.UserByID(ctx, in.DelegateID)
		if err != nil {
			return Invalid("That person does not exist", FieldError{"delegate_id", "That person does not exist"})
		}
		if !du.Active {
			return Invalid("That person has left", FieldError{"delegate_id", "That person has left"})
		}
		if _, err := a.UserByID(ctx, delegator); err != nil {
			return Invalid("That person does not exist", FieldError{"delegator_id", "That person does not exist"})
		}
		if delegator != actor.ID && du.ID == actor.ID && a.holdsApprovalRole(ctx, delegator) {
			return problem(403, "self_delegation", "Not allowed", "An administrator cannot name themselves to cover for an approver. Ask someone else to set this up.")
		}
		if in.EndsAt.Sub(in.StartsAt) > maxDelegation {
			return Invalid("Cover can last at most 90 days", FieldError{"ends_at", "Choose an end date within 90 days of the start"})
		}
		now := a.Clock.Now()
		err = delegation.Validate(delegator, du.ID, in.StartsAt, in.EndsAt, now, func(x, y string) bool { return a.isAllowed(ctx, x, y) })
		switch err {
		case nil:
		case delegation.ErrNotAllowed:
			return problem(422, "delegate_not_allowed", "Not on the allowed list", du.Name+" is not on the list of people who can cover for this approver. An administrator can add them.")
		case delegation.ErrSelf:
			return Invalid("You cannot cover for yourself", FieldError{"delegate_id", "Choose someone else"})
		default:
			return Invalid("The end must be after the start, and in the future", FieldError{"ends_at", "Choose an end date after the start"})
		}
		id = newID()
		if _, err := tx.Exec(ctx, `INSERT INTO delegations (id, delegator_id, delegate_id, starts_at, ends_at, reason, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			id, delegator, du.ID, in.StartsAt.UTC(), in.EndsAt.UTC(), trimmed(in.Reason), actor.ID); err != nil {
			return err
		}
		dr, _ := a.UserByID(ctx, delegator)
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "delegation.created", EntityType: "delegation", EntityID: id,
			Summary: fmt.Sprintf("%s named %s to cover for %s from %s to %s", actor.Name, du.Name, dr.Name, in.StartsAt.UTC().Format("2 Jan 15:04"), in.EndsAt.UTC().Format("2 Jan 15:04 MST")),
			Data:    map[string]any{"delegator_id": delegator, "delegate_id": du.ID, "starts_at": in.StartsAt.UTC().Format(time.RFC3339), "ends_at": in.EndsAt.UTC().Format(time.RFC3339), "reason": trimmed(in.Reason)}}); err != nil {
			return err
		}
		return a.emit(ctx, tx, cloudevent.DelegationStarted, id, cloudevent.DelegationPayload{DelegationID: id, DelegatorID: delegator, DelegateID: du.ID,
			StartsAt: in.StartsAt.UTC().Format(time.RFC3339), EndsAt: in.EndsAt.UTC().Format(time.RFC3339)})
	})
	if err != nil {
		return Delegation{}, err
	}
	return a.getDelegation(ctx, id)
}

func (a *App) getDelegation(ctx context.Context, id string) (Delegation, error) {
	list, err := a.queryDelegations(ctx, `WHERE d.id=$1::uuid`, id)
	if err != nil || len(list) == 0 {
		return Delegation{}, NotFound("delegation")
	}
	return list[0], nil
}

func (a *App) queryDelegations(ctx context.Context, where string, args ...any) ([]Delegation, error) {
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := a.Q(ctx).Query(ctx, `SELECT d.id::text, d.delegator_id::text, d.delegate_id::text, d.starts_at, d.ends_at, d.reason, d.revoked_at FROM delegations d `+where+` ORDER BY d.starts_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Delegation{}
	now := a.Clock.Now()
	for rows.Next() {
		var d Delegation
		var x, y string
		if err := rows.Scan(&d.ID, &x, &y, &d.StartsAt, &d.EndsAt, &d.Reason, &d.RevokedAt); err != nil {
			return nil, err
		}
		d.Delegator, d.Delegate = snap.Ref(x), snap.Ref(y)
		d.State = string(delegation.Delegation{StartsAt: d.StartsAt, EndsAt: d.EndsAt, RevokedAt: d.RevokedAt}.StateAt(now))
		out = append(out, d)
	}
	return out, rows.Err()
}

func (a *App) ListDelegations(ctx context.Context, actor User) ([]Delegation, error) {
	if actor.Has("admin") || actor.Has("coo") || actor.Has("finance") || actor.Has("auditor") {
		return a.queryDelegations(ctx, ``)
	}
	return a.queryDelegations(ctx, `WHERE d.delegator_id=$1::uuid OR d.delegate_id=$1::uuid`, actor.ID)
}

func (a *App) RevokeDelegation(ctx context.Context, actor User, id string) error {
	return a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		d, err := a.getDelegation(ctx, id)
		if err != nil {
			return err
		}
		if d.Delegator.ID != actor.ID && !actor.Has("admin") {
			return Forbidden("Only the person who is away, or an administrator, can end cover")
		}
		if d.State == "revoked" || d.State == "ended" {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE delegations SET revoked_at=$2 WHERE id=$1`, id, a.Clock.Now()); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "delegation.revoked", EntityType: "delegation", EntityID: id,
			Summary: fmt.Sprintf("%s ended cover by %s for %s", actor.Name, d.Delegate.DisplayName, d.Delegator.DisplayName), Data: map[string]any{}})
	})
}

type AllowedPair struct {
	DelegatorID string `json:"delegator_id"`
	DelegateID  string `json:"delegate_id"`
}

func (a *App) ListDelegationAllowed(ctx context.Context) ([]AllowedPair, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT delegator_id::text, delegate_id::text FROM delegation_allowed ORDER BY 1,2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AllowedPair{}
	for rows.Next() {
		var p AllowedPair
		if err := rows.Scan(&p.DelegatorID, &p.DelegateID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CandidatesFor lists who the person may name as cover.
func (a *App) CandidatesFor(ctx context.Context, delegatorID string) ([]UserRef, error) {
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := a.Q(ctx).Query(ctx, `SELECT delegate_id::text FROM delegation_allowed WHERE delegator_id=$1::uuid`, delegatorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserRef{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if u, ok := snap.Users[id]; ok && u.Active {
			out = append(out, snap.Ref(id))
		}
	}
	return out, rows.Err()
}

func (a *App) ReplaceDelegationAllowed(ctx context.Context, actor User, pairs []AllowedPair) error {
	if !actor.Has("admin") {
		return Forbidden("Only an administrator can change who may cover for whom")
	}
	return a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		existing, err := a.ListDelegationAllowed(ctx)
		if err != nil {
			return err
		}
		had := map[AllowedPair]bool{}
		for _, p := range existing {
			had[p] = true
		}
		if _, err := tx.Exec(ctx, `DELETE FROM delegation_allowed`); err != nil {
			return err
		}
		for _, p := range pairs {
			if p.DelegatorID == p.DelegateID || !validUUID(p.DelegatorID) || !validUUID(p.DelegateID) {
				return Invalid("Each pair needs two different people")
			}
			if p.DelegateID == actor.ID && !had[p] && a.holdsApprovalRole(ctx, p.DelegatorID) {
				return problem(403, "self_delegation", "Not allowed", "An administrator cannot add themselves as cover for an approver.")
			}
			if _, err := tx.Exec(ctx, `INSERT INTO delegation_allowed (delegator_id, delegate_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, p.DelegatorID, p.DelegateID); err != nil {
				return err
			}
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "delegation.allowlist_changed", EntityType: "delegation_allowed",
			Summary: fmt.Sprintf("%s changed who may cover for whom (%d pairs)", actor.Name, len(pairs)), Data: map[string]any{"pairs": len(pairs)}})
	})
}

// ActingFor lists the approvers the person may decide for right now.
func (a *App) ActingFor(ctx context.Context, actor User) ([]Delegation, error) {
	all, err := a.queryDelegations(ctx, `WHERE d.delegate_id=$1::uuid AND d.revoked_at IS NULL AND d.starts_at<=$2 AND d.ends_at>$2`, actor.ID, a.Clock.Now())
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, d := range all {
		if a.isAllowed(ctx, d.Delegator.ID, d.Delegate.ID) {
			out = append(out, d)
		}
	}
	return out, nil
}
