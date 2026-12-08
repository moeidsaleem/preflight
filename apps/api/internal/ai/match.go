package ai

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// RequestReader lists requests that may still receive an invoice (approved, not yet invoiced or
// paid). The service layer adapts worker core's repository to it.
type RequestReader interface {
	OpenForInvoice(ctx context.Context) ([]Candidate, error)
}

// MatcherConfig tunes the scorer. Zero values give the defaults.
type MatcherConfig struct {
	AmountTolerance float64       // fraction, default 0.05
	WindowBefore    time.Duration // invoice may predate approval by this much
	WindowAfter     time.Duration // and follow it by this much
	MaxCandidates   int
}

// DeterministicMatcher implements Matcher with weighted signals. It only proposes.
type DeterministicMatcher struct{ cfg MatcherConfig }

var _ Matcher = (*DeterministicMatcher)(nil)

func NewMatcher(cfg MatcherConfig) *DeterministicMatcher {
	if cfg.AmountTolerance <= 0 {
		cfg.AmountTolerance = 0.05
	}
	if cfg.WindowBefore == 0 {
		cfg.WindowBefore = 7 * 24 * time.Hour
	}
	if cfg.WindowAfter == 0 {
		cfg.WindowAfter = 180 * 24 * time.Hour
	}
	if cfg.MaxCandidates == 0 {
		cfg.MaxCandidates = 5
	}
	return &DeterministicMatcher{cfg: cfg}
}

const (
	wSupplier  = 0.35
	wAmount    = 0.30
	wReference = 0.15
	wDate      = 0.10
	wProject   = 0.10
)

// Match ranks candidates best first (score >= 0.2 only, at most MaxCandidates). The first entry
// carries the recommended action; the rest are alternatives for a person to choose from.
func (m *DeterministicMatcher) Match(_ context.Context, inv *Extraction, cands []Candidate) ([]Match, error) {
	out := []Match{}
	if inv == nil {
		return out, nil
	}
	for _, c := range cands {
		if c.AlreadyPaid {
			continue
		}
		if r := m.score(inv, c); r.Score >= 0.2 {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].RequestID < out[j].RequestID
	})
	if len(out) > m.cfg.MaxCandidates {
		out = out[:m.cfg.MaxCandidates]
	}
	if len(out) == 0 {
		return out, nil
	}
	if len(out) > 1 && out[0].Action == ActionProposeMatch && out[0].Score-out[1].Score < 0.05 {
		out[0].Action = ActionReview
		out[0].Reasons = append(out[0].Reasons, "two requests score almost the same; a person should choose")
	}
	if inv.NeedsReview && out[0].Action == ActionProposeMatch {
		out[0].Action = ActionReview
		out[0].Reasons = append(out[0].Reasons, "the invoice reading has low confidence or flags; check it first")
	}
	for i := 1; i < len(out); i++ { // alternatives are never a recommendation
		if out[i].Action == ActionProposeMatch {
			out[i].Action = ActionReview
		}
	}
	return out, nil
}

func (m *DeterministicMatcher) score(inv *Extraction, c Candidate) Match {
	r := Match{RequestID: c.RequestID, Signals: map[string]float64{}, Reasons: []string{}}
	total := 0.0
	add := func(signal string, weight, s float64, text string) {
		r.Signals[signal] = round2(s)
		r.Reasons = append(r.Reasons, signal+": "+text)
		total += weight * s
	}

	sim := supplierSimilarity(inv.SupplierName(), c.Vendor)
	if sim < 0.5 {
		sim = 0
	}
	add("supplier", wSupplier, sim, fmt.Sprintf("%q vs %q", inv.SupplierName(), c.Vendor))

	inm := inv.Total()
	sameCur := inm.Currency != "" && inm.Currency == c.Total.Currency && c.Total.AmountMinor > 0
	var rel, amountS float64
	switch {
	case inm.AmountMinor <= 0:
		add("amount", wAmount, 0, "invoice amount not read")
	case !sameCur:
		add("amount", wAmount, 0, fmt.Sprintf("currency %s vs %s: not compared without the locked rate", inm.Currency, c.Total.Currency))
	default:
		rel = float64(inm.AmountMinor-c.Total.AmountMinor) / float64(c.Total.AmountMinor)
		if math.Abs(rel) <= m.cfg.AmountTolerance {
			amountS = 1 - 0.3*math.Abs(rel)/m.cfg.AmountTolerance
		}
		add("amount", wAmount, amountS, fmt.Sprintf("invoice %s %s vs approved %s (%+.1f%%)",
			FormatMinor(inm.AmountMinor, inm.Currency), inm.Currency, FormatMinor(c.Total.AmountMinor, c.Total.Currency), rel*100))
	}

	refS, refText := 0.0, "no purchase order or request reference on the invoice"
	for _, f := range []*Field[string]{inv.PORef, inv.InvoiceNumber} {
		if f == nil || f.Value == "" {
			continue
		}
		nv := normRef(f.Value)
		if (c.PORef != "" && nv == normRef(c.PORef)) || (c.Number != "" && strings.Contains(nv, normRef(c.Number))) {
			refS, refText = 1, fmt.Sprintf("%q matches", f.Value)
			break
		}
		refText = fmt.Sprintf("%q does not match", f.Value)
	}
	add("reference", wReference, refS, refText)

	dateS, dateText := 0.0, "invoice date not read"
	approved, aok := time.Parse(time.RFC3339, c.ApprovedAt)
	if aok != nil {
		approved, aok = time.Parse("2006-01-02", c.ApprovedAt)
	}
	if t, ok := parseDate(inv.IssueDate); ok && aok == nil {
		switch {
		case t.Before(approved.Add(-m.cfg.WindowBefore)):
			dateText = "invoice is dated before the request was approved"
		case t.After(approved.Add(m.cfg.WindowAfter)):
			dateS, dateText = 0.3, "invoice is dated long after approval"
		default:
			dateS, dateText = 1, "invoice date is within the expected window after approval"
		}
	}
	add("date", wDate, dateS, dateText)

	projS, projText := 0.0, "no project or trip named on the invoice"
	hay := ""
	if inv.PORef != nil {
		hay += " " + normRef(inv.PORef.Value)
	}
	if inv.InvoiceNumber != nil {
		hay += " " + normRef(inv.InvoiceNumber.Value)
	}
	for _, l := range inv.LineItems {
		hay += " " + normRef(l.Description)
	}
	for _, key := range []string{c.ProjectKey, c.Project} {
		if k := normRef(key); len(k) >= 3 && strings.Contains(hay, k) {
			projS, projText = 1, fmt.Sprintf("mentions %q", key)
			break
		}
	}
	add("project", wProject, projS, projText)

	r.Score = round2(total)
	r.Action = ActionNone
	switch {
	case sim >= 0.6 && sameCur && rel > m.cfg.AmountTolerance && (sim >= 0.8 || refS == 1):
		r.Action = ActionProposeRevision
		r.Reasons = append(r.Reasons, "amount: invoice is above the approved amount; a revision must be approved before payment")
		r.Score = math.Max(r.Score, 0.5)
	case r.Score >= 0.7 && sim >= 0.8 && amountS >= 0.7:
		r.Action = ActionProposeMatch
	case r.Score >= 0.45:
		r.Action = ActionReview
	}
	return r
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

var legalWords = map[string]bool{"ltd": true, "limited": true, "llc": true, "fze": true, "fzco": true, "fzc": true, "sarl": true, "sa": true,
	"pty": true, "inc": true, "co": true, "company": true, "gmbh": true, "plc": true, "lda": true, "sprl": true, "the": true, "and": true, "of": true}

var stripMarks = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

func normName(s string) []string {
	s, _, _ = transform.String(stripMarks, strings.ToLower(s))
	f := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	// join runs of single letters: "f z e" (from "F.Z.E.") becomes "fze"
	var merged []string
	run := ""
	for _, w := range f {
		if len([]rune(w)) == 1 && unicode.IsLetter([]rune(w)[0]) {
			run += w
			continue
		}
		if run != "" {
			merged, run = append(merged, run), ""
		}
		merged = append(merged, w)
	}
	if run != "" {
		merged = append(merged, run)
	}
	out := merged[:0]
	for _, w := range merged {
		if !legalWords[w] {
			out = append(out, w)
		}
	}
	return out
}

func normRef(s string) string {
	s, _, _ = transform.String(stripMarks, strings.ToLower(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// supplierSimilarity blends token overlap with trigram Dice on the name without legal suffixes.
func supplierSimilarity(a, b string) float64 {
	ta, tb := normName(a), normName(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	set := map[string]bool{}
	for _, w := range ta {
		set[w] = true
	}
	inter := 0
	seen := map[string]bool{}
	for _, w := range tb {
		if set[w] && !seen[w] {
			inter++
		}
		seen[w] = true
	}
	union := len(set) + len(seen) - inter
	jac := float64(inter) / float64(union)
	dice := trigramDice(strings.Join(ta, " "), strings.Join(tb, " "))
	return math.Max(jac, dice)
}

func trigramDice(a, b string) float64 {
	grams := func(s string) map[string]int {
		s = "  " + s + " "
		r := []rune(s)
		m := map[string]int{}
		for i := 0; i+3 <= len(r); i++ {
			m[string(r[i:i+3])]++
		}
		return m
	}
	ga, gb := grams(a), grams(b)
	var inter, na, nb int
	for k, v := range ga {
		na += v
		if w, ok := gb[k]; ok {
			inter += min(v, w)
		}
	}
	for _, v := range gb {
		nb += v
	}
	if na+nb == 0 {
		return 0
	}
	return 2 * float64(inter) / float64(na+nb)
}
