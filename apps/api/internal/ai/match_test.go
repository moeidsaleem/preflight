package ai

import (
	"context"
	"testing"
)

func inv(supplier string, minor int64, cur, po, num, issue string) *Extraction {
	e := &Extraction{Confidence: 0.95, Kind: "invoice", Supplier: &Field[string]{Value: supplier, Confidence: 0.95},
		Amount: &Field[Money]{Value: Money{minor, cur}, Confidence: 0.95}}
	if po != "" {
		e.PORef = &Field[string]{Value: po, Confidence: 0.9}
	}
	if num != "" {
		e.InvoiceNumber = &Field[string]{Value: num, Confidence: 0.9}
	}
	if issue != "" {
		e.IssueDate = &Field[string]{Value: issue, Confidence: 0.9}
	}
	return e
}

func req(id, vendor string, minor int64, cur string) Candidate {
	return Candidate{RequestID: id, Number: "PF-2026-" + id, Title: "t " + id, Vendor: vendor, Total: Money{minor, cur}, ApprovedAt: "2026-11-25T09:00:00Z"}
}

func TestMatchTable(t *testing.T) {
	meridian := req("0147", "Meridian Assay FZE", 2268000, "AED")
	meridian.PORef = "PO-LUB-0147"
	meridian.Project, meridian.ProjectKey = "LUB Tailings Reprocessing Study", "LUB"
	haulage := req("0201", "Kolwezi Heavy Haulage SARL", 1845000, "USD")
	reagents := req("0300", "Cape Reagents (Pty) Ltd", 9630000, "ZAR")
	paid := req("0999", "Meridian Assay FZE", 2268000, "AED")
	paid.AlreadyPaid = true

	cases := []struct {
		name       string
		inv        *Extraction
		cands      []Candidate
		wantTop    string
		wantAction string
		minScore   float64
	}{
		{"exact match with PO", inv("Meridian Assay FZE", 2268000, "AED", "PO-LUB-0147", "MA-INV-20931", "2026-12-03"),
			[]Candidate{haulage, meridian, reagents}, "0147", ActionProposeMatch, 0.9},
		{"supplier spelled differently, legal suffix dropped", inv("Meridian Assay", 2268000, "AED", "", "", "2026-12-03"),
			[]Candidate{meridian, haulage}, "0147", ActionProposeMatch, 0.7},
		{"amount within 5 percent tolerance", inv("Meridian Assay FZE", 2300000, "AED", "PO-LUB-0147", "", "2026-12-03"),
			[]Candidate{meridian}, "0147", ActionProposeMatch, 0.8},
		{"invoice 60 percent above approved proposes a revision", inv("Meridian Assay FZE", 3628800, "AED", "PO-LUB-0147", "", "2026-12-03"),
			[]Candidate{meridian}, "0147", ActionProposeRevision, 0.5},
		{"different currency is not compared", inv("Meridian Assay FZE", 2268000, "USD", "PO-LUB-0147", "", "2026-12-03"),
			[]Candidate{meridian}, "0147", ActionReview, 0.4},
		{"invoice dated before approval", inv("Meridian Assay FZE", 2268000, "AED", "PO-LUB-0147", "", "2026-10-01"),
			[]Candidate{meridian}, "0147", ActionProposeMatch, 0.8},
		{"unrelated supplier gives no match", inv("Highveld Safety Supplies (Pty) Ltd", 486000, "USD", "", "", "2026-12-04"),
			[]Candidate{meridian, haulage, reagents}, "", ActionNone, 0},
		{"already paid request is never proposed", inv("Meridian Assay FZE", 2268000, "AED", "PO-LUB-0147", "", "2026-12-03"),
			[]Candidate{paid}, "", ActionNone, 0},
		{"no reference but exact supplier, amount and date", inv("Kolwezi Heavy Haulage", 1845000, "USD", "", "", "2026-12-03"),
			[]Candidate{haulage}, "0201", ActionProposeMatch, 0.7},
	}
	m := NewMatcher(MatcherConfig{})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := m.Match(context.Background(), c.inv, c.cands)
			if err != nil {
				t.Fatal(err)
			}
			if c.wantTop == "" {
				if len(got) != 0 {
					t.Fatalf("want no candidates, got %+v", got)
				}
				return
			}
			if len(got) == 0 || got[0].RequestID != c.wantTop {
				t.Fatalf("top = %+v, want %s", got, c.wantTop)
			}
			if got[0].Action != c.wantAction {
				t.Errorf("action %s want %s (score %.2f, %v)", got[0].Action, c.wantAction, got[0].Score, got[0].Reasons)
			}
			if got[0].Score < c.minScore {
				t.Errorf("score %.2f < %.2f", got[0].Score, c.minScore)
			}
			if len(got[0].Reasons) < 5 || len(got[0].Signals) != 5 {
				t.Errorf("want reasons for every signal: %+v", got[0])
			}
		})
	}
}

func TestMatchRankedBestFirstAndAlternativesNeverRecommended(t *testing.T) {
	a := req("1", "Meridian Assay FZE", 2268000, "AED")
	b := req("2", "Meridian Assay FZE", 2268000, "AED")
	b.PORef = "PO-X"
	got, _ := NewMatcher(MatcherConfig{}).Match(context.Background(), inv("Meridian Assay FZE", 2268000, "AED", "PO-X", "", "2026-12-03"), []Candidate{a, b})
	if len(got) != 2 || got[0].RequestID != "2" || got[0].Score <= got[1].Score {
		t.Fatalf("ranking: %+v", got)
	}
	if got[1].Action == ActionProposeMatch {
		t.Fatal("alternative must not be a recommendation")
	}
}

func TestMatchTieDowngradesToReview(t *testing.T) {
	a, b := req("1", "Meridian Assay FZE", 2268000, "AED"), req("2", "Meridian Assay FZE", 2268000, "AED")
	got, _ := NewMatcher(MatcherConfig{}).Match(context.Background(), inv("Meridian Assay FZE", 2268000, "AED", "", "", "2026-12-03"), []Candidate{a, b})
	if got[0].Action != ActionReview {
		t.Fatalf("tie should need a person: %+v", got[0])
	}
}

func TestMatchLowConfidenceInvoiceNeverRecommended(t *testing.T) {
	r := req("1", "Meridian Assay FZE", 2268000, "AED")
	r.PORef = "PO-1"
	e := inv("Meridian Assay FZE", 2268000, "AED", "PO-1", "", "2026-12-03")
	e.Amount.Confidence = 0.3
	e.NeedsReview = e.computeNeedsReview()
	got, _ := NewMatcher(MatcherConfig{}).Match(context.Background(), e, []Candidate{r})
	if got[0].Action != ActionReview {
		t.Fatalf("got %s", got[0].Action)
	}
}

func TestMatchNeverAutoPaysByConstruction(t *testing.T) {
	// The Matcher interface returns data only; the action vocabulary has no "pay" or "approve".
	for _, a := range []string{ActionProposeMatch, ActionProposeRevision, ActionReview, ActionNone} {
		if a == "pay" || a == "approve" || a == "confirm" {
			t.Fatal(a)
		}
	}
}

func TestMatchNilAndEmpty(t *testing.T) {
	m := NewMatcher(MatcherConfig{})
	if got, err := m.Match(context.Background(), nil, nil); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	if got, _ := m.Match(context.Background(), &Extraction{}, []Candidate{req("1", "X", 1, "USD")}); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestMatchDeterministic(t *testing.T) {
	c := []Candidate{req("3", "Meridian Assay FZE", 2268000, "AED"), req("1", "Meridian Assay FZE", 2268000, "AED"), req("2", "Meridian Assay FZE", 2268000, "AED")}
	m := NewMatcher(MatcherConfig{})
	a, _ := m.Match(context.Background(), inv("Meridian Assay FZE", 2268000, "AED", "", "", ""), c)
	b, _ := m.Match(context.Background(), inv("Meridian Assay FZE", 2268000, "AED", "", "", ""), c)
	for i := range a {
		if a[i].RequestID != b[i].RequestID || a[i].Score != b[i].Score {
			t.Fatal("non-deterministic")
		}
	}
	if a[0].RequestID != "1" {
		t.Fatalf("ties break by id: %s", a[0].RequestID)
	}
}

func TestSupplierSimilarity(t *testing.T) {
	cases := []struct {
		a, b string
		min  float64
		max  float64
	}{
		{"Meridian Assay FZE", "MERIDIAN ASSAY F.Z.E.", 0.9, 1},
		{"Cape Reagents (Pty) Ltd", "Cape Reagents", 0.99, 1},
		{"Société Générale Kolwezi SARL", "Societe Generale Kolwezi", 0.99, 1},
		{"Meridian Assay", "Highveld Safety", 0, 0.3},
		{"", "x", 0, 0},
	}
	for _, c := range cases {
		if got := supplierSimilarity(c.a, c.b); got < c.min || got > c.max {
			t.Errorf("%q vs %q = %.2f not in [%.2f,%.2f]", c.a, c.b, got, c.min, c.max)
		}
	}
}
