// Package delegation: time-boxed cover for an approver by the one person they pick.
package delegation

import (
	"errors"
	"strings"
	"time"
	"unicode"
)

var (
	ErrWindow = errors.New("delegation window is invalid")
	ErrSelf   = errors.New("cannot delegate to yourself")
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

func Validate(delegatorID, delegateID string, start, end, now time.Time) error {
	switch {
	case delegatorID == delegateID:
		return ErrSelf
	case !end.After(start):
		return ErrWindow
	case !end.After(now):
		return ErrWindow
	}
	return nil
}

// Overlaps reports whether d, unless revoked, shares any time with [start, end).
func (d Delegation) Overlaps(start, end time.Time) bool {
	return d.RevokedAt == nil && start.Before(d.EndsAt) && d.StartsAt.Before(end)
}

// Covering returns the delegation under which actor may decide for approverID right now, if any.
func Covering(actorID, approverID string, ds []Delegation, now time.Time) (Delegation, bool) {
	for _, d := range ds {
		if d.DelegatorID == approverID && d.DelegateID == actorID && d.ActiveAt(now) {
			return d, true
		}
	}
	return Delegation{}, false
}

// Pays reports whether the supplier on a request looks like the person themselves. Preflight has no payee field, so
// this matches their email address, or every part of their name, in the supplier name.
func Pays(supplier, name, email string) bool {
	words := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			m[w] = true
		}
		return m
	}
	if email != "" && strings.Contains(strings.ToLower(supplier), strings.ToLower(email)) {
		return true
	}
	have, want := words(supplier), words(name)
	if len(want) == 0 {
		return false
	}
	for w := range want {
		if !have[w] {
			return false
		}
	}
	return true
}
