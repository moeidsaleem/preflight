package workflow_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	. "github.com/moeidsaleem/preflight/apps/api/internal/domain/workflow"
)

var guardCases = []Facts{
	{MoreStepsPending: true},
	{MoreStepsPending: false},
	{Revision: Decrease},
	{Revision: WithinTol},
	{Revision: AboveTol},
}

// Every state x command pair: either the table allows it and Next lands in a declared target,
// or Next refuses with ErrIllegal. Nothing else exists.
func TestEveryStateCommandPair(t *testing.T) {
	pairs, legal := 0, 0
	for _, s := range AllStates {
		for _, c := range AllCommands {
			pairs++
			tr, ok := Lookup(s, c)
			if !ok {
				if _, err := Next(s, c, Facts{}); !errors.Is(err, ErrIllegal) {
					t.Errorf("%s + %s: want ErrIllegal, got %v", s, c, err)
				}
				continue
			}
			legal++
			declared := map[State]bool{}
			for _, out := range tr.Outcomes {
				declared[out.To] = true
			}
			reached := false
			for _, f := range guardCases {
				res, err := Next(s, c, f)
				if err != nil {
					continue
				}
				reached = true
				if !declared[res.To] {
					t.Errorf("%s + %s -> %s is not a declared outcome", s, c, res.To)
				}
				if res.From != s || res.Cmd != c {
					t.Errorf("result lost its origin: %+v", res)
				}
			}
			if !reached {
				t.Errorf("%s + %s: no facts reach any outcome", s, c)
			}
		}
	}
	t.Logf("%d state x command pairs checked, %d legal, %d refused", pairs, legal, pairs-legal)
}

func TestTerminalStatesHaveNoExit(t *testing.T) {
	for _, s := range []State{Closed, Rejected, Withdrawn, Cancelled} {
		if !IsTerminal(s) {
			t.Errorf("%s must be terminal", s)
		}
		for _, c := range AllCommands {
			if _, err := Next(s, c, Facts{MoreStepsPending: true, Revision: Decrease}); err == nil {
				t.Errorf("%s accepted %s", s, c)
			}
		}
	}
}

func TestNothingEntersDraft(t *testing.T) {
	for _, tr := range Table {
		for _, out := range tr.Outcomes {
			if out.To == Draft && tr.From != Draft {
				t.Errorf("%s + %s re-enters draft", tr.From, tr.Cmd)
			}
		}
	}
}

func TestEveryStateReachableFromDraft(t *testing.T) {
	seen := map[State]bool{Draft: true}
	queue := []State{Draft}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		for _, tr := range Table {
			if tr.From != s {
				continue
			}
			for _, out := range tr.Outcomes {
				if !seen[out.To] {
					seen[out.To] = true
					queue = append(queue, out.To)
				}
			}
		}
	}
	for _, s := range AllStates {
		if !seen[s] {
			t.Errorf("%s unreachable", s)
		}
	}
}

func TestEveryNonTerminalCanEnd(t *testing.T) {
	// no dead ends: from every state some path reaches a terminal state
	for _, s := range AllStates {
		seen := map[State]bool{s: true}
		queue := []State{s}
		ends := IsTerminal(s)
		for len(queue) > 0 && !ends {
			cur := queue[0]
			queue = queue[1:]
			for _, tr := range Table {
				if tr.From != cur {
					continue
				}
				for _, out := range tr.Outcomes {
					if IsTerminal(out.To) {
						ends = true
					}
					if !seen[out.To] {
						seen[out.To] = true
						queue = append(queue, out.To)
					}
				}
			}
		}
		if !ends {
			t.Errorf("%s cannot reach a terminal state", s)
		}
	}
}

func TestTableShape(t *testing.T) {
	for _, tr := range Table {
		if len(tr.Who) == 0 {
			t.Errorf("%s + %s names no actor", tr.From, tr.Cmd)
		}
		guarded := 0
		for _, out := range tr.Outcomes {
			if out.Guard != Always {
				guarded++
			}
		}
		if guarded != 0 && guarded != len(tr.Outcomes) {
			t.Errorf("%s + %s mixes guarded and unguarded outcomes", tr.From, tr.Cmd)
		}
	}
}

// Named after the call.
func TestTranscriptScenarios(t *testing.T) {
	cases := []struct {
		name  string
		from  State
		cmd   Command
		facts Facts
		want  State
	}{
		{"Nadia: before anybody spends anything they put it in", Draft, Submit, Facts{}, Submitted},
		{"Daniel: manager approves, IT still to come", Submitted, ApproveStep, Facts{MoreStepsPending: true}, InReview},
		{"Nadia: and then it is approved, that is it", InReview, ApproveStep, Facts{}, Approved},
		{"Tom: if it is rejected they need to say why (state only; reason is checked by the service)", InReview, Reject, Facts{}, Rejected},
		{"Tom: somebody changes it after it is approved, 5000 then 8: revision pending, amount stays locked", Approved, Revise, Facts{Revision: AboveTol}, RevisionPending},
		{"Tom: quotes do change, a small bump needs only Finance", Approved, Revise, Facts{Revision: WithinTol}, RevisionPending},
		{"Tom: a cheaper quote is recorded, nobody is asked again", Approved, Revise, Facts{Revision: Decrease}, Approved},
		{"Tom: approved amount stands if the larger quote is refused", RevisionPending, Reject, Facts{}, Approved},
		{"Tom: when the invoice comes in we can release the payment", Approved, RecordInvoice, Facts{}, Invoiced},
		{"Tom: what has been paid", Invoiced, MarkPaid, Facts{}, Paid},
		{"Tom: you cannot pay what has not been invoiced", Approved, MarkPaid, Facts{}, ""},
		{"Auditors: nothing leaves closed", Closed, Submit, Facts{}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := Next(c.from, c.cmd, c.facts)
			if c.want == "" {
				if err == nil {
					t.Fatalf("expected refusal, got %s", res.To)
				}
				return
			}
			if err != nil || res.To != c.want {
				t.Fatalf("got %v %v want %s", res.To, err, c.want)
			}
		})
	}
}

// The diagram in docs is generated from the table; this fails when someone edits one and not the other.
func TestMermaidDocInSync(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "..", "docs", "state-machine.md")
	want := "# Request state machine\n\nGenerated from `apps/api/internal/domain/workflow/machine.go` (`UPDATE_DOCS=1 go test ./internal/domain/workflow`). Do not edit by hand.\n\n```mermaid\n" + Mermaid() + "```\n"
	if os.Getenv("UPDATE_DOCS") != "" {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing %s: run UPDATE_DOCS=1 go test ./internal/domain/workflow", path)
	}
	if string(got) != want {
		t.Fatalf("docs/state-machine.md is stale: run UPDATE_DOCS=1 go test ./internal/domain/workflow")
	}
}
