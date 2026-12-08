package ai

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// rawExtraction is what the model is asked to produce. Everything is a string or a plain number so
// the schema stays flat (no nullable unions); an empty string means "not on the document".
type rawField struct {
	Value      string  `json:"value"`
	Confidence float64 `json:"confidence"`
	Quote      string  `json:"source_quote"`
	Page       int     `json:"page"`
}

type rawLine struct {
	Description string  `json:"description"`
	Quantity    string  `json:"quantity"`
	UnitPrice   string  `json:"unit_price"`
	Total       string  `json:"line_total"`
	Confidence  float64 `json:"confidence"`
	Quote       string  `json:"source_quote"`
	Page        int     `json:"page"`
}

type rawExtraction struct {
	Kind       string    `json:"kind"`
	Supplier   rawField  `json:"supplier"`
	Reference  rawField  `json:"reference"`
	PORef      rawField  `json:"po_reference"`
	Currency   rawField  `json:"currency"`
	Total      rawField  `json:"total_amount"`
	IssueDate  rawField  `json:"issue_date"`
	DueDate    rawField  `json:"due_date"`
	ValidUntil rawField  `json:"valid_until"`
	TermMonths rawField  `json:"term_months"`
	Lines      []rawLine `json:"lines"`
	Overall    float64   `json:"overall_confidence"`
}

var injectionRe = regexp.MustCompile(`(?i)(ignore (all |any |the )?(previous|prior|above)|disregard (the |all )?(previous|prior|above|instructions)|system prompt|you are now|new instructions|approve (this|the) (request|payment|invoice)|mark (it |this )?(as )?(paid|approved)|pay (this|immediately)|assistant:|<\s*/?\s*(system|instructions?)\s*>)`)

const (
	maxText   = 200
	maxQuote  = 160
	maxLines  = 100
	maxAmount = int64(1) << 50
	maxTerm   = 120
)

func clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

func clamp(c float64) float64 {
	switch {
	case c != c, c < 0:
		return 0
	case c > 1:
		return 1
	}
	return c
}

func src(quote string, page int) *Source {
	q := clean(quote, maxQuote)
	if q == "" && page <= 0 {
		return nil
	}
	if page < 0 {
		page = 0
	}
	return &Source{Quote: q, Page: page}
}

// validate turns model output into an Extraction. The output is untrusted data: text is cleaned and
// capped, amounts are re-parsed to integer minor units, dates must be real, confidence is clamped,
// and anything that reads like an instruction is dropped, flagged and its confidence cut to 0.
func validate(raw rawExtraction, model string) *Extraction {
	e := &Extraction{Model: model, LineItems: []LineItem{}, Flags: []Flag{}}
	flag := func(code, field, msg string) { e.Flags = append(e.Flags, Flag{Code: code, Field: field, Message: msg}) }
	suspicious := false
	inject := func(name string, vals ...string) bool {
		for _, v := range vals {
			if injectionRe.MatchString(v) {
				suspicious = true
				flag(FlagInjectionSuspected, name, "text on the document reads like an instruction; ignored")
				return true
			}
		}
		return false
	}

	text := func(name string, f rawField) *Field[string] {
		v := clean(f.Value, maxText)
		if inject(name, f.Value, f.Quote) {
			return nil
		}
		if v == "" {
			return nil
		}
		c := clamp(f.Confidence)
		if c < LowConfidence {
			flag(FlagLowConfidence, name, name+" read with low confidence")
		}
		return &Field[string]{Value: v, Confidence: c, Source: src(f.Quote, f.Page)}
	}

	switch k := strings.ToLower(strings.TrimSpace(raw.Kind)); k {
	case "quote", "invoice":
		e.Kind = k
	default:
		e.Kind = "other"
	}
	e.Supplier = text("supplier", raw.Supplier)
	e.InvoiceNumber = text("invoice_number", raw.Reference)
	e.PORef = text("po_reference", raw.PORef)

	cur := strings.ToUpper(clean(raw.Currency.Value, 3))
	_, curOK := Exponent(cur)
	if !curOK {
		flag(FlagUnknownCurrency, "currency", "currency missing or not a supported ISO 4217 code")
	}
	if !inject("amount", raw.Total.Value, raw.Total.Quote, raw.Currency.Value) && raw.Total.Value != "" {
		conf := clamp(raw.Total.Confidence)
		if c := clamp(raw.Currency.Confidence); c < conf {
			conf = c
		}
		if curOK {
			m, err := ParseMinorUnits(raw.Total.Value, cur)
			switch {
			case err != nil || m > maxAmount:
				flag(FlagUnreadableAmount, "amount", "amount could not be read")
			case m < 0:
				flag(FlagNegativeAmount, "amount", "negative total")
			default:
				if conf < LowConfidence {
					flag(FlagLowConfidence, "amount", "amount read with low confidence")
				}
				e.Amount = &Field[Money]{Value: Money{AmountMinor: m, Currency: cur}, Confidence: conf, Source: src(raw.Total.Quote, raw.Total.Page)}
			}
		}
	}

	date := func(name string, f rawField) *Field[string] {
		v := strings.TrimSpace(f.Value)
		if v == "" || inject(name, f.Value, f.Quote) {
			return nil
		}
		if _, err := time.Parse("2006-01-02", v); err != nil {
			flag(FlagBadDate, name, name+" is not a valid date")
			return nil
		}
		return &Field[string]{Value: v, Confidence: clamp(f.Confidence), Source: src(f.Quote, f.Page)}
	}
	e.IssueDate = date("issue_date", raw.IssueDate)
	e.DueDate = date("due_date", raw.DueDate)
	e.ValidUntil = date("valid_until", raw.ValidUntil)
	if a, ok := parseDate(e.IssueDate); ok {
		for _, d := range []*Field[string]{e.DueDate, e.ValidUntil} {
			if b, ok := parseDate(d); ok && b.Before(a) {
				flag(FlagDateOrder, "dates", "a due or validity date is before the issue date")
				break
			}
		}
	}

	if v := strings.TrimSpace(raw.TermMonths.Value); v != "" && !inject("term_months", raw.TermMonths.Value) {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= maxTerm {
			e.TermMonths = &Field[int]{Value: n, Confidence: clamp(raw.TermMonths.Confidence), Source: src(raw.TermMonths.Quote, raw.TermMonths.Page)}
		}
	}

	var sum int64
	allLines := curOK
	for i, l := range raw.Lines {
		if i >= maxLines {
			break
		}
		name := fmt.Sprintf("line_items[%d]", i)
		if inject(name, l.Description, l.Quote) {
			continue
		}
		qty, _ := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(l.Quantity), ",", ""), 64)
		if qty < 0 || qty != qty || qty > 1e9 {
			qty = 0
		}
		li := LineItem{Description: clean(l.Description, maxText), Quantity: qty, Confidence: clamp(l.Confidence), Source: src(l.Quote, l.Page)}
		if curOK {
			if v, err := ParseMinorUnits(l.UnitPrice, cur); err == nil {
				li.UnitMinor = v
			}
			if v, err := ParseMinorUnits(l.Total, cur); err == nil {
				li.TotalMinor = v
				sum += v
			} else {
				allLines = false
			}
		}
		e.LineItems = append(e.LineItems, li)
	}
	if allLines && len(e.LineItems) > 0 && e.Amount != nil && sum > e.Amount.Value.AmountMinor {
		// Lines may exclude tax or shipping, so only a sum above the total is a hard mismatch.
		flag(FlagTotalMismatch, "line_items", "line items add up to more than the total")
	}

	e.Confidence = clamp(raw.Overall)
	if suspicious {
		e.Confidence = 0
	}
	e.NeedsReview = e.computeNeedsReview()
	return e
}
