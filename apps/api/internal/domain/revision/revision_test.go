package revision_test

import (
	"testing"

	. "github.com/moeidsaleem/preflight/apps/api/internal/domain/revision"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/workflow"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name      string
		old, new  int64
		tol       int
		want      Class
		wantGuard workflow.Guard
	}{
		{"Tom: approved for 5000 then someone makes it 8 (+60%) re-runs approval", 500_000, 800_000, 10, AboveTolerance, workflow.AboveTol},
		{"Tom: quotes do change, +5% needs Finance only", 500_000, 525_000, 10, WithinTolerance, workflow.WithinTol},
		{"exactly +10% is still within tolerance", 500_000, 550_000, 10, WithinTolerance, workflow.WithinTol},
		{"one cent over +10% re-runs approval", 500_000, 550_001, 10, AboveTolerance, workflow.AboveTol},
		{"cheaper quote is recorded only", 500_000, 450_000, 10, Decreased, workflow.Decrease},
		{"same amount, other text edit", 500_000, 500_000, 10, Unchanged, workflow.Decrease},
		{"tolerance 0 means any increase re-runs approval", 500_000, 500_001, 0, AboveTolerance, workflow.AboveTol},
		{"tolerance is configurable: 25% allows +20%", 500_000, 600_000, 25, WithinTolerance, workflow.WithinTol},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _ := Classify(c.old, c.new, c.tol)
			if got != c.want {
				t.Fatalf("got %s want %s", got, c.want)
			}
			if got.Guard() != c.wantGuard {
				t.Fatalf("guard %s want %s", got.Guard(), c.wantGuard)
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
