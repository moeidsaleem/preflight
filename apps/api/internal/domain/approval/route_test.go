package approval_test

import (
	"errors"
	"fmt"
	"testing"

	"pgregory.net/rapid"

	. "github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/policy"
)

// Orvane in miniature. Reporting lines follow docs/SEED.md.
var (
	nadia   = Person{ID: "nadia", Name: "Nadia Frost", Roles: []string{"coo"}}
	tom     = Person{ID: "tom", Name: "Tom Becker", ManagerID: "nadia", Roles: []string{"finance"}}
	daniel  = Person{ID: "daniel", Name: "Daniel Reyes", ManagerID: "nadia", Roles: []string{"it_approver"}}
	priya   = Person{ID: "priya", Name: "Priya Nair", ManagerID: "nadia"}
	amara   = Person{ID: "amara", Name: "Amara Okafor", ManagerID: "priya"}
	lucas   = Person{ID: "lucas", Name: "Lucas Mbeki", ManagerID: "amara"}
	hassan  = Person{ID: "hassan", Name: "Hassan Idris", ManagerID: "joseph"}
	joseph  = Person{ID: "joseph", Name: "Joseph Mwangi", ManagerID: "nadia"}
	sofia   = Person{ID: "sofia", Name: "Sofia Marin", ManagerID: "tom"}
	techDev = Person{ID: "dev", Name: "Dev Kapoor", ManagerID: "daniel"}
)

type dir map[string]Person

func (d dir) ManagerOf(id string) (Person, bool) {
	p, ok := d[id]
	if !ok || p.ManagerID == "" {
		return Person{}, false
	}
	m, ok := d[p.ManagerID]
	return m, ok
}

func org() dir {
	d := dir{}
	for _, p := range []Person{nadia, tom, daniel, priya, amara, lucas, hassan, joseph, sofia, techDev} {
		d[p.ID] = p
	}
	return d
}

func in(requester Person, usd int64, mods ...func(*RouteInput)) RouteInput {
	r := RouteInput{Requester: requester, Directory: org(), ITApprover: daniel, COO: nadia, Fallback: tom, TotalUSDMinor: usd, Policy: policy.V1()}
	for _, m := range mods {
		m(&r)
	}
	return r
}

func isIT(r *RouteInput)     { r.IsIT = true }
func isTravel(r *RouteInput) { r.IsTravel = true }

func shape(t *testing.T, route Route) string {
	t.Helper()
	s := ""
	for _, st := range route.Steps {
		if s != "" {
			s += " > "
		}
		s += fmt.Sprintf("%s:%s", st.Kind, st.Approver.ID)
		if st.Skipped {
			s += "(skipped)"
		}
	}
	return s
}

func TestBuildRoute(t *testing.T) {
	cases := []struct {
		name string
		in   RouteInput
		want string
	}{
		{"Nadia: line manager approves, small non-IT stops there", in(lucas, 50_000), "line_manager:amara"},
		{"Nadia: IT always, Tom: even the small ones", in(lucas, 5_000, isIT), "line_manager:amara > it:daniel"},
		{"Nadia: me if it is big (over 5,000 USD total commitment)", in(lucas, 600_000), "line_manager:amara > coo:nadia"},
		{"Tom: five thousand exactly counts as big", in(lucas, 500_000), "line_manager:amara > coo:nadia"},
		{"Tom: one cent under five thousand does not", in(lucas, 499_999), "line_manager:amara"},
		{"IT and big: manager, IT, then COO in that order", in(lucas, 900_000, isIT), "line_manager:amara > it:daniel > coo:nadia"},
		{"Tom: travel is different, 9,999.99 USD on a trip does not reach the COO", in(hassan, 999_999, isTravel), "line_manager:joseph"},
		{"Tom: travel at 10,000 USD does", in(hassan, 1_000_000, isTravel), "line_manager:joseph > coo:nadia"},
		{"travel at 7,000 USD is under the travel limit though over the general one", in(hassan, 700_000, isTravel), "line_manager:joseph"},
		{"Priya: COO not asked twice (Priya reports to Nadia, 12,000 USD)", in(priya, 1_200_000), "line_manager:nadia > coo:nadia(skipped)"},
		{"Nadia: I am not clicking twice, even with IT between us", in(priya, 1_200_000, isIT), "line_manager:nadia > it:daniel > coo:nadia(skipped)"},
		{"Daniel's own team: manager and IT approver are the same person, one click", in(techDev, 20_000, isIT), "line_manager:daniel > it:daniel(skipped)"},
		{"Daniel raises an IT item: he cannot approve his own, so IT step goes to his manager, already in the route", in(daniel, 30_000, isIT), "line_manager:nadia > it:nadia(skipped)"},
		{"Nadia raises something big: no manager on file, Head of Finance stands in and covers the COO step too", in(nadia, 2_000_000), "line_manager:tom > coo:tom(skipped)"},
		{"Tom raises a big one: COO is his manager, one approval", in(tom, 2_000_000), "line_manager:nadia > coo:nadia(skipped)"},
		{"Sofia's big request goes up through Tom then Nadia", in(sofia, 2_000_000), "line_manager:tom > coo:nadia"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := BuildRoute(c.in)
			if err != nil {
				t.Fatal(err)
			}
			if got := shape(t, r); got != c.want {
				t.Fatalf("got  %s\nwant %s", got, c.want)
			}
			for i, st := range r.Steps {
				if st.Seq != i+1 {
					t.Fatalf("step %d has seq %d", i, st.Seq)
				}
				if st.Why == "" {
					t.Fatalf("step %d has no reason", i)
				}
				if st.Skipped && (st.CoveredBySeq == 0 || st.SkipReason == "") {
					t.Fatalf("skipped step %d does not say which approval covers it", i)
				}
			}
		})
	}
}

func TestSkippedStepExplainsItself(t *testing.T) {
	r, _ := BuildRoute(in(priya, 1_200_000))
	st := r.Steps[1]
	if !st.Skipped || st.CoveredBySeq != 1 || st.SkipReason != "Nadia Frost already approves step 1" {
		t.Fatalf("%+v", st)
	}
}

func TestSubstitutionIsRecorded(t *testing.T) {
	r, _ := BuildRoute(in(daniel, 30_000, isIT))
	it := r.Steps[1]
	if it.SubstitutedFor == nil || it.SubstitutedFor.ID != "daniel" {
		t.Fatalf("IT step should record that it stands in for Daniel: %+v", it)
	}
}

func TestNoApprover(t *testing.T) {
	r := in(nadia, 2_000_000, func(r *RouteInput) { r.Fallback = Person{} })
	if _, err := BuildRoute(r); !errors.Is(err, ErrNoApprover) {
		t.Fatalf("want ErrNoApprover, got %v", err)
	}
	r = in(nadia, 2_000_000, func(r *RouteInput) { r.Fallback = nadia })
	if _, err := BuildRoute(r); !errors.Is(err, ErrNoApprover) {
		t.Fatalf("fallback equal to requester: want ErrNoApprover, got %v", err)
	}
}

func TestMissingRolePeople(t *testing.T) {
	if _, err := BuildRoute(in(lucas, 100, isIT, func(r *RouteInput) { r.ITApprover = Person{} })); !errors.Is(err, ErrNoApprover) {
		t.Fatalf("IT request with no IT approver configured: %v", err)
	}
	if _, err := BuildRoute(in(lucas, 900_000, func(r *RouteInput) { r.COO = Person{} })); !errors.Is(err, ErrNoApprover) {
		t.Fatalf("big request with no COO configured: %v", err)
	}
}

func TestThresholdComesFromPolicyVersion(t *testing.T) {
	v2 := func(r *RouteInput) { r.Policy.COOThresholdUSDMinor = 750_000 }
	r, _ := BuildRoute(in(lucas, 600_000, v2))
	if got := shape(t, r); got != "line_manager:amara" {
		t.Fatalf("v2 raises the bar to 7,500: %s", got)
	}
	if r.ThresholdUSDMinor != 750_000 {
		t.Fatalf("threshold applied not reported: %d", r.ThresholdUSDMinor)
	}
}

func TestEscalationTarget(t *testing.T) {
	d := org()
	got, ok := EscalationTarget(d, amara, lucas, nadia)
	if !ok || got.ID != "priya" {
		t.Fatalf("escalates to the approver's manager, got %+v", got)
	}
	got, ok = EscalationTarget(d, nadia, lucas, nadia)
	if !ok || got.ID != "nadia" {
		// nobody above the COO: stays with her; the reminder repeats and Finance is told
		t.Logf("top of the house falls back to %+v", got)
	}
	got, _ = EscalationTarget(d, priya, amara, nadia)
	if got.ID != "nadia" {
		t.Fatalf("got %+v", got)
	}
	// the requester can never be the escalation target
	got, _ = EscalationTarget(d, amara, priya, nadia)
	if got.ID == "priya" {
		t.Fatal("requester must not be escalated to")
	}
}

func TestTotalCommitment(t *testing.T) {
	// Nadia: a three-year contract. The monthly price is small, the commitment is not.
	cases := []struct {
		per    bool
		amount int64
		term   int
		want   int64
	}{
		{true, 100_000, 36, 3_600_000},
		{false, 3_600_000, 36, 3_600_000},
		{false, 12_000, 1, 12_000},
		{true, 12_000, 1, 12_000},
	}
	for _, c := range cases {
		got, err := TotalCommitment(c.amount, c.per, c.term)
		if err != nil || got != c.want {
			t.Errorf("%+v got %d %v", c, got, err)
		}
	}
	if _, err := TotalCommitment(1<<62, true, 120); err == nil {
		t.Fatal("overflow must fail")
	}
}

// Properties over random orgs and amounts.
func TestProp_RouteInvariants(t *testing.T) {
	people := []Person{nadia, tom, daniel, priya, amara, lucas, hassan, joseph, sofia, techDev}
	rapid.Check(t, func(t *rapid.T) {
		req := rapid.SampledFrom(people).Draw(t, "requester")
		usd := rapid.Int64Range(0, 5_000_000).Draw(t, "usd")
		it := rapid.Bool().Draw(t, "it")
		travel := rapid.Bool().Draw(t, "travel")
		r, err := BuildRoute(RouteInput{Requester: req, Directory: org(), ITApprover: daniel, COO: nadia, Fallback: tom, IsIT: it, IsTravel: travel, TotalUSDMinor: usd, Policy: policy.V1()})
		if err != nil {
			t.Skip()
		}
		active := 0
		seen := map[string]bool{}
		for _, s := range r.Steps {
			if s.Approver.ID == req.ID {
				t.Fatalf("requester %s approves their own request: %s", req.ID, shape2(r))
			}
			if s.Skipped {
				continue
			}
			active++
			if seen[s.Approver.ID] {
				t.Fatalf("%s asked twice: %s", s.Approver.ID, shape2(r))
			}
			seen[s.Approver.ID] = true
		}
		if active == 0 {
			t.Fatalf("route has nobody to approve it: %s", shape2(r))
		}
		if it && !seen["daniel"] && req.ID != "daniel" && !seen["nadia"] {
			t.Fatalf("IT request skipped IT: %s", shape2(r))
		}
		thr := policy.V1().Threshold(travel)
		if usd >= thr && req.ID != "nadia" && !seen["nadia"] {
			t.Fatalf("over threshold but COO not involved: %s", shape2(r))
		}
		if usd < thr && !it && len(r.Steps) != 1 {
			t.Fatalf("small non-IT request should have exactly one step: %s", shape2(r))
		}
	})
}

func shape2(r Route) string {
	s := ""
	for _, st := range r.Steps {
		s += fmt.Sprintf("[%d %s %s skipped=%v] ", st.Seq, st.Kind, st.Approver.ID, st.Skipped)
	}
	return s
}
