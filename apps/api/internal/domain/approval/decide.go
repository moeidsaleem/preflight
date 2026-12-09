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
	OnBehalfOfID string // set when a delegate decided for the approver
}

// CanDecide says whether actor may decide the step now, and for whom. A delegate acts "on behalf of" the approver,
// inside the delegation window and only if still on the allowed list. Nobody decides their own request, directly or by cover.
func CanDecide(step StepRef, requesterID, actorID string, ds []delegation.Delegation, allowed delegation.Allowlist, now time.Time) (Decision, error) {
	return CanDecideFor(step, []string{requesterID}, actorID, ds, allowed, now)
}

// CanDecideFor is CanDecide for a request with more than one person standing in the requester's place: the person
// who raised it and, after a leaver handover, its current owner. Neither of them, nor anyone covering for either,
// nor anyone deciding on behalf of either, may decide.
func CanDecideFor(step StepRef, askerIDs []string, actorID string, ds []delegation.Delegation, allowed delegation.Allowlist, now time.Time) (Decision, error) {
	if step.Status != Pending {
		return Decision{}, ErrStepNotActive
	}
	asker := func(id string) bool {
		for _, a := range askerIDs {
			if a != "" && a == id {
				return true
			}
		}
		return false
	}
	if asker(actorID) {
		return Decision{}, ErrSelfApproval
	}
	for _, a := range askerIDs {
		if a == "" {
			continue
		}
		if _, ok := delegation.Covering(actorID, a, ds, allowed, now); ok {
			return Decision{}, ErrSelfApproval
		}
	}
	var dec Decision
	switch {
	case actorID == step.ApproverID:
		dec = Decision{ActorID: actorID}
	case step.EscalatedToID != "" && actorID == step.EscalatedToID:
		dec = Decision{ActorID: actorID, OnBehalfOfID: step.ApproverID}
	default:
		if _, ok := delegation.Covering(actorID, step.ApproverID, ds, allowed, now); !ok {
			return Decision{}, ErrNotApprover
		}
		dec = Decision{ActorID: actorID, OnBehalfOfID: step.ApproverID}
	}
	if dec.OnBehalfOfID != "" && asker(dec.OnBehalfOfID) {
		return Decision{}, ErrSelfApproval
	}
	return dec, nil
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
