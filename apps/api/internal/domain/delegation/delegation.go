// Package delegation: time-boxed cover for an approver, only by people on an allowed list.
package delegation

import (
	"errors"
	"time"
)

var (
	ErrNotAllowed = errors.New("delegate is not on the allowed list")
	ErrWindow     = errors.New("delegation window is invalid")
	ErrSelf       = errors.New("cannot delegate to yourself")
)

type Delegation struct {
	ID          string
	DelegatorID string
	DelegateID  string
	StartsAt    time.Time
	EndsAt      time.Time
	RevokedAt   *time.Time
}

type State string

const (
	Scheduled State = "scheduled"
	Active    State = "active"
	Ended     State = "ended"
	Revoked   State = "revoked"
)

func (d Delegation) StateAt(t time.Time) State {
	switch {
	case d.RevokedAt != nil && !t.Before(*d.RevokedAt):
		return Revoked
	case t.Before(d.StartsAt):
		return Scheduled
	case !t.Before(d.EndsAt):
		return Ended
	}
	return Active
}

func (d Delegation) ActiveAt(t time.Time) bool { return d.StateAt(t) == Active }

// Allowlist answers "may delegate cover for delegator?".
type Allowlist func(delegatorID, delegateID string) bool

func Validate(delegatorID, delegateID string, start, end, now time.Time, allowed Allowlist) error {
	switch {
	case delegatorID == delegateID:
		return ErrSelf
	case !end.After(start):
		return ErrWindow
	case !end.After(now):
		return ErrWindow
	case !allowed(delegatorID, delegateID):
		return ErrNotAllowed
	}
	return nil
}

// Covering returns the delegation under which actor may decide for approverID right now, if any.
// The allowlist is checked again at decision time so removing someone from it takes effect at once.
func Covering(actorID, approverID string, ds []Delegation, allowed Allowlist, now time.Time) (Delegation, bool) {
	for _, d := range ds {
		if d.DelegatorID == approverID && d.DelegateID == actorID && d.ActiveAt(now) && allowed(approverID, actorID) {
			return d, true
		}
	}
	return Delegation{}, false
}
