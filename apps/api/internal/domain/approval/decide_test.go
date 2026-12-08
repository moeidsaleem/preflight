package approval_test

import (
	"errors"
	"testing"
	"time"

	. "github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/delegation"
)

var t0 = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

func allowed(pairs ...[2]string) delegation.Allowlist {
	return func(a, b string) bool {
		for _, p := range pairs {
			if p[0] == a && p[1] == b {
				return true
			}
		}
		return false
	}
}

func TestCanDecide(t *testing.T) {
	step := StepRef{ID: "s1", Seq: 1, Kind: COO, ApproverID: "nadia", Status: Pending}
	away := delegation.Delegation{DelegatorID: "nadia", DelegateID: "omar", StartsAt: t0.Add(-time.Hour), EndsAt: t0.Add(72 * time.Hour)}
	al := allowed([2]string{"nadia", "omar"})
	cases := []struct {
		name     string
		step     StepRef
		req      string
		actor    string
		ds       []delegation.Delegation
		al       delegation.Allowlist
		want     error
		onBehalf string
	}{
		{"the approver decides", step, "lucas", "nadia", nil, al, nil, ""},
		{"Tom: nobody approves their own request", step, "nadia", "nadia", nil, al, ErrSelfApproval, ""},
		{"a stranger cannot decide", step, "lucas", "tom", nil, al, ErrNotApprover, ""},
		{"Nadia: Omar covers while I am on the flight, and the record says on behalf of", step, "lucas", "omar", []delegation.Delegation{away}, al, nil, "nadia"},
		{"Nadia: not just anyone, Daniel is not on my list", step, "lucas", "daniel", []delegation.Delegation{{DelegatorID: "nadia", DelegateID: "daniel", StartsAt: t0.Add(-time.Hour), EndsAt: t0.Add(time.Hour)}}, al, ErrNotApprover, ""},
		{"cover has ended", step, "lucas", "omar", []delegation.Delegation{{DelegatorID: "nadia", DelegateID: "omar", StartsAt: t0.Add(-48 * time.Hour), EndsAt: t0.Add(-time.Hour)}}, al, ErrNotApprover, ""},
		{"a delegate cannot approve their own request through cover", step, "omar", "omar", []delegation.Delegation{away}, al, ErrSelfApproval, ""},
		{"overdue and escalated: the manager it went to may decide, on behalf of the approver", StepRef{ID: "s1", ApproverID: "nadia", Status: Pending, EscalatedToID: "priya"}, "lucas", "priya", nil, al, nil, "nadia"},
		{"already decided", StepRef{ID: "s1", ApproverID: "nadia", Status: Approved}, "lucas", "nadia", nil, al, ErrStepNotActive, ""},
		{"not their turn yet", StepRef{ID: "s2", ApproverID: "nadia", Status: Waiting}, "lucas", "nadia", nil, al, ErrStepNotActive, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := CanDecide(c.step, c.req, c.actor, c.ds, c.al, t0)
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v want %v", err, c.want)
			}
			if err == nil && d.OnBehalfOfID != c.onBehalf {
				t.Fatalf("on behalf of %q want %q", d.OnBehalfOfID, c.onBehalf)
			}
		})
	}
}

func TestReasonAndPayer(t *testing.T) {
	for _, r := range []string{"", "  ", "no"} {
		if RequireReason(r) == nil {
			t.Errorf("Tom: a rejection needs a reason, %q passed", r)
		}
	}
	if RequireReason("Over budget for this quarter") != nil {
		t.Error("valid reason refused")
	}
	if !errors.Is(CanPay("amara", "amara"), ErrPayerIsAsker) || CanPay("tom", "amara") != nil {
		t.Error("payer must differ from requester")
	}
}

func TestStepProgression(t *testing.T) {
	steps := []StepRef{
		{ID: "a", Seq: 1, Status: Approved},
		{ID: "b", Seq: 2, Status: Pending},
		{ID: "c", Seq: 3, Status: Skipped},
		{ID: "d", Seq: 4, Status: Waiting},
	}
	if NextToActivate(steps) != -1 {
		t.Fatal("a step is already pending")
	}
	if !MoreSteps(steps, "b") {
		t.Fatal("d still waits after b")
	}
	steps[3].Status = Skipped
	if MoreSteps(steps, "b") {
		t.Fatal("b is the last real step")
	}
	steps[1].Status = Approved
	steps[2].Status = Waiting
	if got := NextToActivate(steps); got != 2 {
		t.Fatalf("next to activate %d", got)
	}
}

func TestDetectSplit(t *testing.T) {
	base := SplitInput{RequesterID: "hassan", Vendor: "Dell Middle East", CategoryID: "hw", ProjectID: "", TotalUSDMinor: 300_000, At: t0, ThresholdUSD: 500_000, WindowDays: 30}
	prior := func(mod func(*Prior)) []Prior {
		p := Prior{ID: "r1", RequesterID: "hassan", Vendor: "dell middle east ", CategoryID: "hw", TotalUSDMinor: 300_000, SubmittedAt: t0.Add(-5 * 24 * time.Hour), Live: true}
		if mod != nil {
			mod(&p)
		}
		return []Prior{p}
	}
	cases := []struct {
		name string
		in   func() SplitInput
		want bool
	}{
		{"two 3,000 laptops from one vendor in five days: flagged", func() SplitInput { i := base; i.History = prior(nil); return i }, true},
		{"vendor name case and spacing do not hide it", func() SplitInput {
			i := base
			i.History = prior(func(p *Prior) { p.Vendor = "DELL MIDDLE EAST" })
			return i
		}, true},
		{"too long ago", func() SplitInput {
			i := base
			i.History = prior(func(p *Prior) { p.SubmittedAt = t0.Add(-40 * 24 * time.Hour) })
			return i
		}, false},
		{"other vendor, other project", func() SplitInput { i := base; i.History = prior(func(p *Prior) { p.Vendor = "Lenovo" }); return i }, false},
		{"same project counts even with another vendor", func() SplitInput {
			i := base
			i.ProjectID = "atlas"
			i.History = prior(func(p *Prior) { p.Vendor = "Lenovo"; p.ProjectID = "atlas" })
			return i
		}, true},
		{"other person", func() SplitInput { i := base; i.History = prior(func(p *Prior) { p.RequesterID = "grace" }); return i }, false},
		{"rejected earlier request does not count", func() SplitInput { i := base; i.History = prior(func(p *Prior) { p.Live = false }); return i }, false},
		{"together still under the threshold", func() SplitInput {
			i := base
			i.TotalUSDMinor = 100_000
			i.History = prior(func(p *Prior) { p.TotalUSDMinor = 100_000 })
			return i
		}, false},
		{"this one is already over, the COO sees it anyway", func() SplitInput { i := base; i.TotalUSDMinor = 600_000; i.History = prior(nil); return i }, false},
		{"other category", func() SplitInput { i := base; i.History = prior(func(p *Prior) { p.CategoryID = "sw" }); return i }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, rel := DetectSplit(c.in())
			if got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
			if got && len(rel) == 0 {
				t.Fatal("flag without related ids")
			}
		})
	}
}
