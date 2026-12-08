package delegation_test

import (
	"testing"
	"time"

	. "github.com/moeidsaleem/preflight/apps/api/internal/domain/delegation"
)

var now = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

func allow(pairs ...[2]string) Allowlist {
	return func(a, b string) bool {
		for _, p := range pairs {
			if p[0] == a && p[1] == b {
				return true
			}
		}
		return false
	}
}

func TestValidate(t *testing.T) {
	al := allow([2]string{"nadia", "omar"}, [2]string{"nadia", "priya"})
	d := func(n int) time.Time { return now.Add(time.Duration(n) * 24 * time.Hour) }
	cases := []struct {
		name       string
		from, to   string
		start, end time.Time
		want       error
	}{
		{"Nadia: I am on a flight half of next month, Omar covers", "nadia", "omar", d(1), d(10), nil},
		{"Nadia: not just anyone, Daniel is not on my list", "nadia", "daniel", d(1), d(10), ErrNotAllowed},
		{"cannot cover for yourself", "nadia", "nadia", d(1), d(10), ErrSelf},
		{"end before start", "nadia", "omar", d(5), d(2), ErrWindow},
		{"a window that already ended", "nadia", "omar", d(-5), d(-1), ErrWindow},
		{"starts in the past but ends in the future is fine", "nadia", "priya", d(-1), d(3), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := Validate(c.from, c.to, c.start, c.end, now, al); err != c.want {
				t.Fatalf("got %v want %v", err, c.want)
			}
		})
	}
}

func TestStateAndCovering(t *testing.T) {
	al := allow([2]string{"nadia", "omar"})
	revoked := now.Add(-time.Hour)
	d := Delegation{DelegatorID: "nadia", DelegateID: "omar", StartsAt: now.Add(-24 * time.Hour), EndsAt: now.Add(72 * time.Hour)}
	if d.StateAt(now) != Active {
		t.Fatal("should be active")
	}
	if _, ok := Covering("omar", "nadia", []Delegation{d}, al, now); !ok {
		t.Fatal("omar covers nadia now")
	}
	if _, ok := Covering("omar", "nadia", []Delegation{d}, al, now.Add(73*time.Hour)); ok {
		t.Fatal("ends on its date")
	}
	if d.StateAt(now.Add(-48*time.Hour)) != Scheduled {
		t.Fatal("scheduled before start")
	}
	if _, ok := Covering("omar", "nadia", []Delegation{d}, allow(), now); ok {
		t.Fatal("removed from allowlist: cover stops at once")
	}
	if _, ok := Covering("daniel", "nadia", []Delegation{d}, al, now); ok {
		t.Fatal("someone else must not inherit")
	}
	if _, ok := Covering("nadia", "omar", []Delegation{d}, al, now); ok {
		t.Fatal("cover is one-directional")
	}
	r := d
	r.RevokedAt = &revoked
	if r.StateAt(now) != Revoked {
		t.Fatal("revoked")
	}
	if _, ok := Covering("omar", "nadia", []Delegation{r}, al, now); ok {
		t.Fatal("revoked delegation must not cover")
	}
}
