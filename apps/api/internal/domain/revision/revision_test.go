package revision_test

import (
	"testing"

	. "github.com/moeidsaleem/preflight/apps/api/internal/domain/revision"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name     string
		old, new int64
		want     Class
	}{
		{"Nadia 3: once approved it is approved, +60% is an increase", 500_000, 800_000, Increased},
		{"Nadia 3: one cent more is an increase", 500_000, 500_001, Increased},
		{"cheaper quote is recorded only", 500_000, 450_000, Decreased},
		{"same amount, other text edit", 500_000, 500_000, Unchanged},
		{"nothing approved yet", 0, 100, Increased},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := Classify(c.old, c.new); got != c.want {
				t.Fatalf("got %s want %s", got, c.want)
			}
		})
	}
}

func TestHashChangesWithAnyApprovedField(t *testing.T) {
	base := Content{Title: "Starlink", AmountMinor: 100, Currency: "USD", TermMonths: 12, FxRate: "1", TotalUSDMinor: 1200}
	h := Hash(base)
	if Hash(base) != h {
		t.Fatal("hash must be stable")
	}
	for name, mut := range map[string]func(c *Content){
		"amount": func(c *Content) { c.AmountMinor++ },
		"term":   func(c *Content) { c.TermMonths++ },
		"vendor": func(c *Content) { c.Vendor = "x" },
		"total":  func(c *Content) { c.TotalUSDMinor++ },
		"quote":  func(c *Content) { c.QuoteID = "q" },
	} {
		c := base
		mut(&c)
		if Hash(c) == h {
			t.Errorf("hash ignored %s", name)
		}
	}
}
