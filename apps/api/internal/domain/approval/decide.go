package approval

import (
	"errors"
	"strings"
	"time"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/delegation"
)

var (
	ErrSelfApproval  = errors.New("you cannot approve your own request")
	ErrNotApprover   = errors.New("this step is not yours to decide")
	ErrStepNotActive = errors.New("this step is not waiting for a decision")
	ErrReasonNeeded  = errors.New("a reason is required")
	ErrPayerIsAsker  = errors.New("the person who pays cannot be the person who asked")
)

type StepStatus string

const (
	Waiting    StepStatus = "waiting"
	Pending    StepStatus = "pending"
	Approved   StepStatus = "approved"
	Rejected   StepStatus = "rejected"
	Skipped    StepStatus = "skipped"
	Superseded StepStatus = "superseded"
)

type StepRef struct {
	ID            string
	Seq           int
	Kind          Kind
	ApproverID    string
	Status        StepStatus
	EscalatedToID string // an overdue step is also open to the person it was escalated to
}

type Decision struct {
	ActorID      string // who clicked
	OnBehalfOfID string // set when someone else decided for the approver
}

// Never delegated. These apply to anyone deciding through cover, never to the approver deciding their own step.
var (
	ErrPaysDelegate = errors.New("the request pays the person covering")
	ErrOwnLine      = errors.New("the request sits in the covering person's own reporting line")
	ErrOverCap      = errors.New("the commitment is above the delegate cap")
)

// Facts is what a decision depends on besides the step. The app loads them; the rules live here.
type Facts struct {
	// AskerIDs stand in the requester's place: who raised it and, after a leaver handover, its owner.
	AskerIDs []string
	ActorID  string
	// Delegations name the actor as the delegate.
	Delegations []delegation.Delegation
	Now         time.Time

	TotalUSDMinor int64
	CapUSDMinor   int64 // zero means no cap
	// PaysActor: the supplier is the actor.
	PaysActor bool
	// AskerInActorLine: an asker is above or below the actor in the reporting line.
	AskerInActorLine bool
	// EscalationStands: the actor is above the approver (or is the COO), so an escalation to them counts on its own.
	EscalationStands bool
	// The Head of Finance may decide what is above the cap while the COO has cover running.
	ActorIsHeadOfFinance bool
	ApproverIsCOO        bool
	ApproverAway         bool
}

// CanDecide says whether the actor may decide the step now, and for whom. Nobody decides their own request, directly
// or by cover.
func CanDecide(step StepRef, f Facts) (Decision, error) {
	if step.Status != Pending {
		return Decision{}, ErrStepNotActive
	}
	asker := func(id string) bool {
		for _, a := range f.AskerIDs {
			if a != "" && a == id {
				return true
			}
		}
		return false
	}
	if asker(f.ActorID) {
		return Decision{}, ErrSelfApproval
	}
	for _, a := range f.AskerIDs {
		if a == "" {
			continue
		}
		if _, ok := delegation.Covering(f.ActorID, a, f.Delegations, f.Now); ok {
			return Decision{}, ErrSelfApproval
		}
	}
	if f.ActorID == step.ApproverID {
		return Decision{ActorID: f.ActorID}, nil
	}
	if asker(step.ApproverID) {
		return Decision{}, ErrSelfApproval
	}
	behalf := Decision{ActorID: f.ActorID, OnBehalfOfID: step.ApproverID}
	overCap := f.CapUSDMinor > 0 && f.TotalUSDMinor > f.CapUSDMinor
	financeStandsIn := f.ActorIsHeadOfFinance && f.ApproverIsCOO && overCap

	_, covering := delegation.Covering(f.ActorID, step.ApproverID, f.Delegations, f.Now)
	switch {
	case covering || (financeStandsIn && f.ApproverAway):
	case f.EscalationStands && step.EscalatedToID == f.ActorID:
		return behalf, nil
	default:
		return Decision{}, ErrNotApprover
	}
	switch {
	case f.PaysActor:
		return Decision{}, ErrPaysDelegate
	case f.AskerInActorLine:
		return Decision{}, ErrOwnLine
	case overCap && !financeStandsIn:
		return Decision{}, ErrOverCap
	}
	return behalf, nil
}

// RequireReason enforces "if it's rejected they need to say why".
func RequireReason(reason string) error {
	if len(strings.TrimSpace(reason)) < 3 {
		return ErrReasonNeeded
	}
	return nil
}

// CanPay: whoever marks it paid is not the requester.
func CanPay(payerID, requesterID string) error {
	if payerID == requesterID {
		return ErrPayerIsAsker
	}
	return nil
}

// NextToActivate returns the index of the first waiting step after the last decided one, or -1 when nothing is left.
// Skipped steps never activate.
func NextToActivate(steps []StepRef) int {
	for i, s := range steps {
		if s.Status == Waiting {
			return i
		}
		if s.Status == Pending {
			return -1
		}
	}
	return -1
}

// MoreSteps reports whether, once the pending step is approved, another step still needs a decision.
func MoreSteps(steps []StepRef, approvingID string) bool {
	for _, s := range steps {
		if s.ID != approvingID && (s.Status == Waiting || s.Status == Pending) {
			return true
		}
	}
	return false
}
