package delegation_test

import (
	"testing"
	"time"

	. "github.com/moeidsaleem/preflight/apps/api/internal/domain/delegation"
)

var now = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

func TestValidate(t *testing.T) {
	d := func(n int) time.Time { return now.Add(time.Duration(n) * 24 * time.Hour) }
	cases := []struct {
		name       string
		from, to   string
		start, end time.Time
		want       error
	}{
		{"Nadia: I am on a flight half of next month, Omar covers", "nadia", "omar", d(1), d(10), nil},
		{"Nadia 4: one person I pick, whoever that is", "nadia", "daniel", d(1), d(10), nil},
		{"cannot cover for yourself", "nadia", "nadia", d(1), d(10), ErrSelf},
		{"end before start", "nadia", "omar", d(5), d(2), ErrWindow},
		{"a window that already ended", "nadia", "omar", d(-5), d(-1), ErrWindow},
		{"starts in the past but ends in the future is fine", "nadia", "priya", d(-1), d(3), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := Validate(c.from, c.to, c.start, c.end, now); err != c.want {
				t.Fatalf("got %v want %v", err, c.want)
			}
		})
	}
}

func TestStateAndCovering(t *testing.T) {
	revoked := now.Add(-time.Hour)
	d := Delegation{DelegatorID: "nadia", DelegateID: "omar", StartsAt: now.Add(-24 * time.Hour), EndsAt: now.Add(72 * time.Hour)}
	if d.StateAt(now) != Active {
		t.Fatal("should be active")
	}
	if _, ok := Covering("omar", "nadia", []Delegation{d}, now); !ok {
		t.Fatal("omar covers nadia now")
	}
	if _, ok := Covering("omar", "nadia", []Delegation{d}, now.Add(73*time.Hour)); ok {
		t.Fatal("ends on its date")
	}
	if d.StateAt(now.Add(-48*time.Hour)) != Scheduled {
		t.Fatal("scheduled before start")
	}
	if _, ok := Covering("daniel", "nadia", []Delegation{d}, now); ok {
		t.Fatal("someone else must not inherit")
	}
	if _, ok := Covering("nadia", "omar", []Delegation{d}, now); ok {
		t.Fatal("cover is one-directional")
	}
	r := d
	r.RevokedAt = &revoked
	if r.StateAt(now) != Revoked {
		t.Fatal("revoked")
	}
	if _, ok := Covering("omar", "nadia", []Delegation{r}, now); ok {
		t.Fatal("revoked delegation must not cover")
	}
}

func TestOverlaps(t *testing.T) {
	d := Delegation{StartsAt: now, EndsAt: now.Add(48 * time.Hour)}
	if !d.Overlaps(now.Add(24*time.Hour), now.Add(72*time.Hour)) || d.Overlaps(now.Add(48*time.Hour), now.Add(72*time.Hour)) {
		t.Fatal("overlap is half-open")
	}
	d.RevokedAt = &d.StartsAt
	if d.Overlaps(now, now.Add(time.Hour)) {
		t.Fatal("a revoked delegation frees its dates")
	}
}

func TestNadia4_Pays(t *testing.T) {
	cases := []struct {
		supplier string
		want     bool
	}{
		{"Omar Haddad", true}, {"HADDAD, Omar (consulting)", true}, {"omar.haddad@orvane.example", true},
		{"Haddad Trading LLC", false}, {"Omar Brothers", false}, {"", false},
	}
	for _, c := range cases {
		if got := Pays(c.supplier, "Omar Haddad", "omar.haddad@orvane.example"); got != c.want {
			t.Errorf("%q: got %v", c.supplier, got)
		}
	}
}
