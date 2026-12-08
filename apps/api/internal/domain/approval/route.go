// Package approval is the approval engine: who must approve a request, and who may decide a step.
// Pure functions over plain values; the database layer loads the facts and stores the result.
package approval

import (
	"errors"
	"fmt"
	"math"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/policy"
)

var (
	ErrNoApprover = errors.New("no approver can be found for this request")
	ErrOverflow   = errors.New("commitment overflows")
)

type Person struct {
	ID        string
	Name      string
	ManagerID string
	Roles     []string
}

func (p Person) Zero() bool { return p.ID == "" }

// Directory finds the nearest active manager above a person.
type Directory interface {
	ManagerOf(id string) (Person, bool)
}

type Kind string

const (
	LineManager Kind = "line_manager"
	DeptHead    Kind = "dept_head"
	IT          Kind = "it"
	COO         Kind = "coo"
	FinanceAck  Kind = "finance_ack"
)

type RouteInput struct {
	Requester     Person
	Directory     Directory
	ITApprover    Person // zero when none is configured
	COO           Person
	Fallback      Person // stands in when the requester has no manager (Head of Finance in the seed)
	IsIT          bool
	IsTravel      bool
	TotalUSDMinor int64 // full commitment, not the monthly price
	Policy        policy.Config
}

type Step struct {
	Seq            int
	Kind           Kind
	Approver       Person
	Why            string
	Skipped        bool
	CoveredBySeq   int
	SkipReason     string
	SubstitutedFor *Person
}

type Route struct {
	Steps             []Step
	ThresholdUSDMinor int64
	Notes             []string
}

// Active returns the steps a person still has to act on, in order.
func (r Route) Active() []Step {
	var out []Step
	for _, s := range r.Steps {
		if !s.Skipped {
			out = append(out, s)
		}
	}
	return out
}

func TotalCommitment(amountMinor int64, perMonth bool, termMonths int) (int64, error) {
	if !perMonth || termMonths <= 1 {
		return amountMinor, nil
	}
	if amountMinor > 0 && int64(termMonths) > math.MaxInt64/amountMinor {
		return 0, ErrOverflow
	}
	return amountMinor * int64(termMonths), nil
}

// BuildRoute applies the rules from the call, in order: line manager; IT for IT items at any amount;
// the COO when the total commitment reaches the threshold. Nobody approves their own request. An approver
// who already appears earlier in the route is not asked again: their one approval covers the later step.
func BuildRoute(in RouteInput) (Route, error) {
	r := Route{ThresholdUSDMinor: in.Policy.Threshold(in.IsTravel)}
	type want struct {
		kind Kind
		who  Person
		why  string
	}
	var wants []want

	mgr, ok := in.Directory.ManagerOf(in.Requester.ID)
	why := "Line manager"
	if !ok {
		if in.Fallback.Zero() || in.Fallback.ID == in.Requester.ID {
			return r, fmt.Errorf("%w: %s has no manager on record", ErrNoApprover, in.Requester.Name)
		}
		mgr = in.Fallback
		why = "No line manager on record: " + in.Fallback.Name + " approves instead"
	}
	wants = append(wants, want{LineManager, mgr, why})

	if in.IsIT {
		if in.ITApprover.Zero() {
			return r, fmt.Errorf("%w: no IT approver is configured", ErrNoApprover)
		}
		wants = append(wants, want{IT, in.ITApprover, "IT items are reviewed by IT at any amount"})
	}
	if in.TotalUSDMinor >= r.ThresholdUSDMinor {
		if in.COO.Zero() {
			return r, fmt.Errorf("%w: no COO is configured", ErrNoApprover)
		}
		label := "COO approves total commitments from"
		if in.IsTravel {
			label = "COO approves travel commitments from"
		}
		wants = append(wants, want{COO, in.COO, fmt.Sprintf("%s USD %s", label, minorToWhole(r.ThresholdUSDMinor))})
	}

	firstSeq := map[string]int{}
	for i, w := range wants {
		who, sub, err := noSelfApproval(in, w.who)
		if err != nil {
			return r, err
		}
		st := Step{Seq: i + 1, Kind: w.kind, Approver: who, Why: w.why, SubstitutedFor: sub}
		if sub != nil {
			st.Why += fmt.Sprintf(" (%s cannot approve their own request, so %s does)", sub.Name, who.Name)
		}
		if seq, dup := firstSeq[who.ID]; dup {
			st.Skipped = true
			st.CoveredBySeq = seq
			st.SkipReason = fmt.Sprintf("%s already approves step %d", who.Name, seq)
		} else {
			firstSeq[who.ID] = st.Seq
		}
		r.Steps = append(r.Steps, st)
	}
	return r, nil
}

// noSelfApproval returns who approves in place of the requester when the named approver is the requester.
func noSelfApproval(in RouteInput, approver Person) (Person, *Person, error) {
	if approver.ID != in.Requester.ID {
		return approver, nil, nil
	}
	orig := approver
	cur := approver
	for i := 0; i < 16; i++ {
		next, ok := in.Directory.ManagerOf(cur.ID)
		if !ok {
			if !in.Fallback.Zero() && in.Fallback.ID != in.Requester.ID {
				return in.Fallback, &orig, nil
			}
			return Person{}, nil, fmt.Errorf("%w: nobody above %s can approve for them", ErrNoApprover, orig.Name)
		}
		if next.ID != in.Requester.ID {
			return next, &orig, nil
		}
		cur = next
	}
	return Person{}, nil, ErrNoApprover
}

func minorToWhole(minor int64) string {
	whole := minor / 100
	s := fmt.Sprintf("%d", whole)
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// EscalationTarget is who an overdue step goes to: the approver's manager, never the requester. At the top
// of the house the COO is told instead.
func EscalationTarget(d Directory, approver, requester, coo Person) (Person, bool) {
	cur := approver
	for i := 0; i < 16; i++ {
		next, ok := d.ManagerOf(cur.ID)
		if !ok {
			break
		}
		if next.ID != requester.ID {
			return next, true
		}
		cur = next
	}
	if !coo.Zero() && coo.ID != requester.ID {
		return coo, coo.ID != approver.ID
	}
	return approver, false
}
