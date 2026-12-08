// Package workflow is the request lifecycle as data: one transition table, no other place decides
// what may happen next. Tests and the Mermaid diagram in docs are generated from the same table.
package workflow

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

type State string

const (
	Draft            State = "draft"
	Submitted        State = "submitted"
	InReview         State = "in_review"
	ChangesRequested State = "changes_requested"
	Approved         State = "approved"
	RevisionPending  State = "revision_pending"
	Invoiced         State = "invoiced"
	Paid             State = "paid"
	Closed           State = "closed"
	Rejected         State = "rejected"
	Withdrawn        State = "withdrawn"
	Cancelled        State = "cancelled"
)

var AllStates = []State{Draft, Submitted, InReview, ChangesRequested, Approved, RevisionPending, Invoiced, Paid, Closed, Rejected, Withdrawn, Cancelled}

type Command string

const (
	Edit             Command = "edit"
	Submit           Command = "submit"
	Open             Command = "open"
	ApproveStep      Command = "approve_step"
	Reject           Command = "reject"
	RequestChanges   Command = "request_changes"
	Withdraw         Command = "withdraw"
	Revise           Command = "revise"
	Acknowledge      Command = "acknowledge"
	WithdrawRevision Command = "withdraw_revision"
	RecordInvoice    Command = "record_invoice"
	MarkPaid         Command = "mark_paid"
	Close            Command = "close"
	Cancel           Command = "cancel"
	Delegate         Command = "delegate"
	Escalate         Command = "escalate"
	Remind           Command = "remind"
)

var AllCommands = []Command{Edit, Submit, Open, ApproveStep, Reject, RequestChanges, Withdraw, Revise, Acknowledge, WithdrawRevision, RecordInvoice, MarkPaid, Close, Cancel, Delegate, Escalate, Remind}

// Guard picks between outcomes of one transition. The caller supplies Facts; the table decides.
type Guard string

const (
	Always    Guard = ""
	MoreSteps Guard = "more steps pending"
	LastStep  Guard = "last step approved"
	Decrease  Guard = "amount decreased"
	WithinTol Guard = "increase within tolerance"
	AboveTol  Guard = "increase above tolerance"
)

// Actor is who may issue a command. The service layer maps real people onto these.
type Actor string

const (
	Requester Actor = "requester"
	Approver  Actor = "approver"
	Finance   Actor = "finance"
	System    Actor = "system"
)

// Event names are the CloudEvents of architecture.md section 5 (suffix of com.orvane.preflight.request.<name>.v1).
const (
	EvSubmitted        = "submitted"
	EvStepActivated    = "step_activated"
	EvStepApproved     = "step_approved"
	EvStepRejected     = "step_rejected"
	EvChangesRequested = "changes_requested"
	EvAmountRevised    = "amount_revised"
	EvApproved         = "approved"
	EvInvoiceAttached  = "invoice_attached"
	EvPaymentRecorded  = "payment_recorded"
	EvOverdue          = "approval_overdue"
	EvWithdrawn        = "withdrawn"
	EvCancelled        = "cancelled"
	EvClosed           = "closed"
	EvOpened           = "opened"
	EvDelegated        = "step_delegated"
	EvAcknowledged     = "revision_acknowledged"
)

type Outcome struct {
	Guard   Guard
	To      State
	Effects []string
}

type Transition struct {
	From     State
	Cmd      Command
	Who      []Actor
	Outcomes []Outcome
}

func o(to State, effects ...string) Outcome { return Outcome{To: to, Effects: effects} }
func g(gd Guard, to State, effects ...string) Outcome {
	return Outcome{Guard: gd, To: to, Effects: effects}
}

// Table is the single source of truth.
var Table = []Transition{
	{Draft, Edit, []Actor{Requester}, []Outcome{o(Draft)}},
	{Draft, Submit, []Actor{Requester}, []Outcome{o(Submitted, EvSubmitted, EvStepActivated)}},
	{Draft, Withdraw, []Actor{Requester}, []Outcome{o(Withdrawn, EvWithdrawn)}},

	{Submitted, Open, []Actor{Approver}, []Outcome{o(InReview, EvOpened)}},
	{Submitted, ApproveStep, []Actor{Approver}, []Outcome{g(MoreSteps, InReview, EvStepApproved, EvStepActivated), g(LastStep, Approved, EvStepApproved, EvApproved)}},
	{Submitted, Reject, []Actor{Approver}, []Outcome{o(Rejected, EvStepRejected)}},
	{Submitted, RequestChanges, []Actor{Approver}, []Outcome{o(ChangesRequested, EvChangesRequested)}},
	{Submitted, Withdraw, []Actor{Requester}, []Outcome{o(Withdrawn, EvWithdrawn)}},
	{Submitted, Delegate, []Actor{Approver}, []Outcome{o(Submitted, EvDelegated)}},
	{Submitted, Escalate, []Actor{System}, []Outcome{o(Submitted, EvOverdue)}},
	{Submitted, Remind, []Actor{System}, []Outcome{o(Submitted, EvOverdue)}},

	{InReview, Open, []Actor{Approver}, []Outcome{o(InReview, EvOpened)}},
	{InReview, ApproveStep, []Actor{Approver}, []Outcome{g(MoreSteps, InReview, EvStepApproved, EvStepActivated), g(LastStep, Approved, EvStepApproved, EvApproved)}},
	{InReview, Reject, []Actor{Approver}, []Outcome{o(Rejected, EvStepRejected)}},
	{InReview, RequestChanges, []Actor{Approver}, []Outcome{o(ChangesRequested, EvChangesRequested)}},
	{InReview, Withdraw, []Actor{Requester}, []Outcome{o(Withdrawn, EvWithdrawn)}},
	{InReview, Delegate, []Actor{Approver}, []Outcome{o(InReview, EvDelegated)}},
	{InReview, Escalate, []Actor{System}, []Outcome{o(InReview, EvOverdue)}},
	{InReview, Remind, []Actor{System}, []Outcome{o(InReview, EvOverdue)}},

	{ChangesRequested, Edit, []Actor{Requester}, []Outcome{o(ChangesRequested)}},
	{ChangesRequested, Submit, []Actor{Requester}, []Outcome{o(Submitted, EvSubmitted, EvStepActivated)}},
	{ChangesRequested, Withdraw, []Actor{Requester}, []Outcome{o(Withdrawn, EvWithdrawn)}},

	// Approved: the amount is locked. A revision never edits it in place.
	{Approved, Revise, []Actor{Requester}, []Outcome{
		g(Decrease, Approved, EvAmountRevised),
		g(WithinTol, RevisionPending, EvAmountRevised),
		g(AboveTol, RevisionPending, EvAmountRevised, EvStepActivated),
	}},
	{Approved, RecordInvoice, []Actor{Finance}, []Outcome{o(Invoiced, EvInvoiceAttached)}},
	{Approved, Cancel, []Actor{Requester, Finance}, []Outcome{o(Cancelled, EvCancelled)}},

	{RevisionPending, Open, []Actor{Approver}, []Outcome{o(RevisionPending, EvOpened)}},
	{RevisionPending, ApproveStep, []Actor{Approver}, []Outcome{g(MoreSteps, RevisionPending, EvStepApproved, EvStepActivated), g(LastStep, Approved, EvStepApproved, EvApproved)}},
	{RevisionPending, Reject, []Actor{Approver}, []Outcome{o(Approved, EvStepRejected)}},
	{RevisionPending, Acknowledge, []Actor{Finance}, []Outcome{o(Approved, EvAcknowledged)}},
	{RevisionPending, WithdrawRevision, []Actor{Requester}, []Outcome{o(Approved)}},
	{RevisionPending, Cancel, []Actor{Requester, Finance}, []Outcome{o(Cancelled, EvCancelled)}},
	{RevisionPending, Delegate, []Actor{Approver}, []Outcome{o(RevisionPending, EvDelegated)}},
	{RevisionPending, Escalate, []Actor{System}, []Outcome{o(RevisionPending, EvOverdue)}},
	{RevisionPending, Remind, []Actor{System}, []Outcome{o(RevisionPending, EvOverdue)}},

	{Invoiced, RecordInvoice, []Actor{Finance}, []Outcome{o(Invoiced, EvInvoiceAttached)}},
	{Invoiced, MarkPaid, []Actor{Finance}, []Outcome{o(Paid, EvPaymentRecorded)}},

	{Paid, Close, []Actor{Finance}, []Outcome{o(Closed, EvClosed)}},
}

var (
	ErrIllegal = errors.New("illegal transition")
	ErrGuard   = errors.New("no outcome matches the facts")
	index      map[key]Transition
)

type key struct {
	s State
	c Command
}

func init() {
	index = make(map[key]Transition, len(Table))
	for _, t := range Table {
		k := key{t.From, t.Cmd}
		if _, dup := index[k]; dup {
			panic(fmt.Sprintf("workflow: duplicate transition %s/%s", t.From, t.Cmd))
		}
		index[k] = t
	}
}

// Facts feed the guards.
type Facts struct {
	MoreStepsPending bool
	Revision         Guard // Decrease, WithinTol or AboveTol, for Revise
}

type Result struct {
	From, To State
	Cmd      Command
	Effects  []string
	Who      []Actor
}

func Lookup(from State, cmd Command) (Transition, bool) {
	t, ok := index[key{from, cmd}]
	return t, ok
}

// Next is the only function that moves a request.
func Next(from State, cmd Command, f Facts) (Result, error) {
	t, ok := Lookup(from, cmd)
	if !ok {
		return Result{}, fmt.Errorf("%w: %s while %s", ErrIllegal, cmd, from)
	}
	for _, out := range t.Outcomes {
		if out.matches(cmd, f) {
			return Result{From: from, To: out.To, Cmd: cmd, Effects: out.Effects, Who: t.Who}, nil
		}
	}
	return Result{}, fmt.Errorf("%w: %s while %s", ErrGuard, cmd, from)
}

func (out Outcome) matches(cmd Command, f Facts) bool {
	switch out.Guard {
	case Always:
		return true
	case MoreSteps:
		return f.MoreStepsPending
	case LastStep:
		return !f.MoreStepsPending
	case Decrease, WithinTol, AboveTol:
		return cmd == Revise && f.Revision == out.Guard
	}
	return false
}

func IsTerminal(s State) bool {
	for _, t := range Table {
		if t.From == s {
			return false
		}
	}
	return true
}

// Allowed lists commands legal in a state (used for permissions and UI).
func Allowed(from State) []Command {
	var out []Command
	for _, c := range AllCommands {
		if _, ok := Lookup(from, c); ok {
			out = append(out, c)
		}
	}
	return out
}

// Mermaid renders the table as a state diagram.
func Mermaid() string {
	var b strings.Builder
	b.WriteString("stateDiagram-v2\n")
	b.WriteString("    [*] --> draft\n")
	type edge struct{ from, to State }
	labels := map[edge][]string{}
	var order []edge
	for _, t := range Table {
		for _, out := range t.Outcomes {
			if out.To == t.From && (t.Cmd == Open || t.Cmd == Edit || t.Cmd == Delegate || t.Cmd == Escalate || t.Cmd == Remind) {
				continue // self loops that only add noise
			}
			e := edge{t.From, out.To}
			l := string(t.Cmd)
			if out.Guard != Always {
				l += " [" + string(out.Guard) + "]"
			}
			if _, seen := labels[e]; !seen {
				order = append(order, e)
			}
			labels[e] = append(labels[e], l)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return stateRank(order[i].from) < stateRank(order[j].from) })
	for _, e := range order {
		fmt.Fprintf(&b, "    %s --> %s: %s\n", e.from, e.to, strings.Join(labels[e], " / "))
	}
	for _, s := range AllStates {
		if IsTerminal(s) {
			fmt.Fprintf(&b, "    %s --> [*]\n", s)
		}
	}
	return b.String()
}

func stateRank(s State) int {
	for i, x := range AllStates {
		if x == s {
			return i
		}
	}
	return len(AllStates)
}
