package app

import (
	"context"
	"fmt"
	"sort"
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

// coversSomeone says whether the person holds cover for anyone right now.
func (a *App) coversSomeone(ctx context.Context, userID string) (bool, error) {
	var ok bool
	err := a.Q(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM delegations WHERE delegate_id=$1::uuid AND revoked_at IS NULL AND starts_at<=$2 AND ends_at>$2)`, userID, a.Clock.Now()).Scan(&ok)
	return ok, err
}

// notWhileCovering refuses administrative changes from someone who holds cover for anyone right now.
func (a *App) notWhileCovering(ctx context.Context, actor User, what string) error {
	covering, err := a.coversSomeone(ctx, actor.ID)
	if err != nil {
		return err
	}
	if covering {
		return problem(403, "delegate_cannot_change", "Not allowed", "While you cover for someone you cannot change "+what+".")
	}
	return nil
}

// CreateDelegation: the person who is away picks one person for a set date range. Nobody picks for them.
func (a *App) CreateDelegation(ctx context.Context, actor User, in DelegationInput) (Delegation, error) {
	if in.DelegatorID != "" && in.DelegatorID != actor.ID {
		return Delegation{}, Forbidden("Only the person who is away can choose who covers for them")
	}
	delegator := actor.ID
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
		if in.EndsAt.Sub(in.StartsAt) > maxDelegation {
			return Invalid("Cover can last at most 90 days", FieldError{"ends_at", "Choose an end date within 90 days of the start"})
		}
		switch delegation.Validate(delegator, du.ID, in.StartsAt, in.EndsAt, a.Clock.Now()) {
		case nil:
		case delegation.ErrSelf:
			return Invalid("You cannot cover for yourself", FieldError{"delegate_id", "Choose someone else"})
		default:
			return Invalid("The end must be after the start, and in the future", FieldError{"ends_at", "Choose an end date after the start"})
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "delegation:"+delegator); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM delegations WHERE delegator_id=$1 AND revoked_at IS NULL AND starts_at < $3 AND ends_at > $2)`,
			delegator, in.StartsAt.UTC(), in.EndsAt.UTC()).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return Conflict("one_delegate", "Someone already covers part of those dates. End that cover first: one person at a time.")
		}
		id = newID()
		if _, err := tx.Exec(ctx, `INSERT INTO delegations (id, delegator_id, delegate_id, starts_at, ends_at, reason, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			id, delegator, du.ID, in.StartsAt.UTC(), in.EndsAt.UTC(), trimmed(in.Reason), actor.ID); err != nil {
			return err
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "delegation.created", EntityType: "delegation", EntityID: id,
			Summary: fmt.Sprintf("%s named %s to cover from %s to %s", actor.Name, du.Name, in.StartsAt.UTC().Format("2 Jan 15:04"), in.EndsAt.UTC().Format("2 Jan 15:04 MST")),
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
		if d.Delegate.ID == actor.ID {
			return problem(403, "delegate_cannot_change", "Not allowed", "The person covering cannot change the delegation. Ask the person who named you.")
		}
		if d.Delegator.ID != actor.ID && !actor.Has("admin") {
			return Forbidden("Only the person who is away, or an administrator, can end cover")
		}
		if d.Delegator.ID != actor.ID {
			if err := a.notWhileCovering(ctx, actor, "other people's delegations"); err != nil {
				return err
			}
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

// CandidatesFor lists who the person may name as cover: anyone active but themselves.
func (a *App) CandidatesFor(ctx context.Context, delegatorID string) ([]UserRef, error) {
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	out := []UserRef{}
	for id, u := range snap.Users {
		if id != delegatorID && u.Active {
			out = append(out, snap.Ref(id))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DisplayName < out[j].DisplayName })
	return out, nil
}

// ActingFor lists the approvers the person may decide for right now.
func (a *App) ActingFor(ctx context.Context, actor User) ([]Delegation, error) {
	return a.queryDelegations(ctx, `WHERE d.delegate_id=$1::uuid AND d.revoked_at IS NULL AND d.starts_at<=$2 AND d.ends_at>$2`, actor.ID, a.Clock.Now())
}
