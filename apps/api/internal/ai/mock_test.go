package ai

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFixturesMatchManifestAndMockReadsThem(t *testing.T) {
	var m struct{ Fixtures []fixture }
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Fixtures) != 12 {
		t.Fatalf("want 6 PDFs + 6 PNGs, got %d", len(m.Fixtures))
	}
	mock := NewMock()
	pdfs, pngs := 0, 0
	for _, f := range m.Fixtures {
		b, err := os.ReadFile(filepath.Join("testdata", f.File))
		if err != nil {
			t.Fatal(err)
		}
		if sha(b) != f.SHA256 {
			t.Errorf("%s: hash differs from manifest; rerun scripts/gen_ai_fixtures.py", f.File)
		}
		switch SniffMediaType(b) {
		case "application/pdf":
			pdfs++
		case "image/png":
			pngs++
		default:
			t.Errorf("%s: unexpected type", f.File)
		}
		ex, err := mock.Extract(context.Background(), b, "", f.File)
		if err != nil {
			t.Fatal(err)
		}
		if !ex.Demo || ex.Model != "mock" || ex.FileSHA256 != f.SHA256 {
			t.Errorf("%s meta: %+v", f.File, ex)
		}
		if ex.Amount == nil || ex.Amount.Value.AmountMinor <= 0 || ex.Supplier == nil {
			t.Errorf("%s: incomplete %+v", f.File, ex)
		}
		// every expected line sums to no more than the total, in integer minor units
		var sum int64
		for _, l := range ex.LineItems {
			sum += l.TotalMinor
		}
		if sum != ex.Amount.Value.AmountMinor {
			t.Errorf("%s: lines %d != total %d", f.File, sum, ex.Amount.Value.AmountMinor)
		}
	}
	if pdfs != 6 || pngs != 6 {
		t.Fatalf("pdfs=%d pngs=%d", pdfs, pngs)
	}
}

func TestMockDeterministicAndFlagsPoorScan(t *testing.T) {
	mock := NewMock()
	b, _ := os.ReadFile("testdata/invoice-dar-port-logistics.png")
	a1, _ := mock.Extract(context.Background(), b, "", "")
	a2, _ := mock.Extract(context.Background(), b, "", "")
	j1, _ := json.Marshal(a1)
	j2, _ := json.Marshal(a2)
	if string(j1) != string(j2) {
		t.Fatal("mock must be deterministic")
	}
	if !a1.NeedsReview || a1.Amount.Confidence >= LowConfidence || !a1.HasFlag(FlagLowConfidence) {
		t.Fatalf("poor scan should need review: %+v", a1)
	}
	pdf, _ := os.ReadFile("testdata/invoice-dar-port-logistics.pdf")
	if a, _ := mock.Extract(context.Background(), pdf, "", ""); a.NeedsReview {
		t.Fatal("clean pdf should not need review")
	}
}

func TestMockUnknownDocumentIsStable(t *testing.T) {
	mock := NewMock()
	doc := append([]byte("%PDF-1.7\n"), []byte("some other upload")...)
	a, err := mock.Extract(context.Background(), doc, "", "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := mock.Extract(context.Background(), doc, "", "")
	if a.Supplier.Value != b.Supplier.Value || a.FileSHA256 != sha(doc) {
		t.Fatal("unstable")
	}
	if _, err := mock.Extract(context.Background(), []byte("hello"), "", ""); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestMockMutationDoesNotLeak(t *testing.T) {
	mock := NewMock()
	b, _ := os.ReadFile("testdata/invoice-meridian-assay.pdf")
	a, _ := mock.Extract(context.Background(), b, "", "")
	a.LineItems[0].Description = "changed"
	c, _ := mock.Extract(context.Background(), b, "", "")
	if c.LineItems[0].Description == "changed" {
		t.Fatal("shared state")
	}
}

func TestExtractionJSONContractShape(t *testing.T) {
	b, _ := os.ReadFile("testdata/quote-cape-reagents.pdf")
	ex, _ := NewMock().Extract(context.Background(), b, "", "")
	raw, _ := json.Marshal(ex)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	f, ok := m["fields"].(map[string]any)
	if !ok {
		t.Fatalf("contract requires fields object: %s", raw)
	}
	for _, k := range []string{"supplier", "amount", "invoice_number", "issue_date", "valid_until", "term_months"} {
		if _, ok := f[k]; !ok {
			t.Errorf("missing fields.%s", k)
		}
	}
	if _, ok := m["confidence"].(float64); !ok {
		t.Error("confidence required")
	}
	tm := f["term_months"].(map[string]any)
	if tm["value"].(float64) != 36 {
		t.Errorf("term %v", tm)
	}
	var back Extraction
	if err := json.Unmarshal(raw, &back); err != nil || back.Amount.Value != ex.Amount.Value || back.TermMonths.Value != 36 {
		t.Fatalf("round trip: %v %+v", err, back)
	}
}

type fakeReader struct{ c []Candidate }

func (f fakeReader) OpenForInvoice(context.Context) ([]Candidate, error) { return f.c, nil }

func TestServiceReadAndMatchWithDemoMock(t *testing.T) {
	svc := NewService(NewMock(), nil, nil)
	b, _ := os.ReadFile("testdata/invoice-meridian-assay.pdf")
	rd := fakeReader{[]Candidate{{RequestID: "r1", Number: "PF-0147", Vendor: "Meridian Assay FZE", Total: Money{2268000, "AED"},
		ApprovedAt: "2026-11-25T09:00:00Z", PORef: "PO-LUB-0147"}}}
	ex, ms, err := svc.ReadAndMatch(context.Background(), b, "application/pdf", "i.pdf", rd)
	if err != nil || ex == nil || len(ms) != 1 || ms[0].Action != ActionProposeMatch {
		t.Fatalf("%v %+v %+v", err, ex, ms)
	}
	off := NewService(nil, nil, nil)
	if _, _, err := off.ReadAndMatch(context.Background(), b, "", "", rd); !errors.Is(err, ErrDisabled) {
		t.Fatal(err)
	}
}
