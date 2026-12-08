// Package ai reads quotes and invoices (PDF or image) into structured data and proposes matches
// between invoices and approved requests. It never acts: every output is a proposal for a person.
//
// Go-level API (Extractor, Matcher, Candidate, Match, Money, Field) is the agreed interface from the
// skeleton; additions are additive. Extraction marshals to the OpenAPI Extraction shape
// ({model, confidence, fields:{...}, line_items}) plus extra optional keys.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// ErrDisabled: no ANTHROPIC_API_KEY. The API answers 503 on /extract and the web app hides prefill.
var ErrDisabled = errors.New("ai disabled: no ANTHROPIC_API_KEY")

var (
	ErrTooLarge    = errors.New("ai: document too large")
	ErrUnsupported = errors.New("ai: unsupported document type")
	ErrUpstream    = errors.New("ai: extraction service failed")
	ErrBadOutput   = errors.New("ai: extraction output unusable")
)

// LowConfidence is the threshold below which a value is flagged for a person to check.
const LowConfidence = 0.7

type Money struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

// Source says where a value was read: a short verbatim snippet and a 1-based page.
type Source struct {
	Quote string `json:"quote,omitempty"`
	Page  int    `json:"page,omitempty"`
}

type Field[T any] struct {
	Value      T       `json:"value"`
	Confidence float64 `json:"confidence"`
	Source     *Source `json:"source,omitempty"`
}

type LineItem struct {
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitMinor   int64   `json:"unit_minor"`
	TotalMinor  int64   `json:"total_minor"`
	Confidence  float64 `json:"confidence"`
	Source      *Source `json:"source,omitempty"`
}

// Flag codes shown next to the prefill.
const (
	FlagLowConfidence      = "low_confidence"
	FlagUnknownCurrency    = "unknown_currency"
	FlagUnreadableAmount   = "unreadable_amount"
	FlagTotalMismatch      = "total_mismatch"
	FlagInjectionSuspected = "injection_suspected"
	FlagBadDate            = "bad_date"
	FlagDateOrder          = "date_order"
	FlagNegativeAmount     = "negative_amount"
)

type Flag struct {
	Code    string `json:"code"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// Extraction is a validated reading of one document. Amounts are integer minor units; a nil field
// was not on the document.
type Extraction struct {
	Model         string         `json:"model"`
	Confidence    float64        `json:"confidence"`
	Kind          string         `json:"kind"` // quote | invoice | other
	Supplier      *Field[string] `json:"supplier,omitempty"`
	Amount        *Field[Money]  `json:"amount,omitempty"`
	InvoiceNumber *Field[string] `json:"invoice_number,omitempty"` // quote or invoice number
	PORef         *Field[string] `json:"po_reference,omitempty"`   // PO or request reference printed on it
	IssueDate     *Field[string] `json:"issue_date,omitempty"`
	DueDate       *Field[string] `json:"due_date,omitempty"`
	ValidUntil    *Field[string] `json:"valid_until,omitempty"`
	TermMonths    *Field[int]    `json:"term_months,omitempty"`
	LineItems     []LineItem     `json:"line_items,omitempty"`
	Flags         []Flag         `json:"flags,omitempty"`
	NeedsReview   bool           `json:"needs_review"`
	Demo          bool           `json:"demo,omitempty"` // produced by the mock extractor, not a model
	FileSHA256    string         `json:"file_sha256,omitempty"`
}

type wireFields struct {
	Supplier      *Field[string] `json:"supplier,omitempty"`
	Amount        *Field[Money]  `json:"amount,omitempty"`
	InvoiceNumber *Field[string] `json:"invoice_number,omitempty"`
	PORef         *Field[string] `json:"po_reference,omitempty"`
	IssueDate     *Field[string] `json:"issue_date,omitempty"`
	DueDate       *Field[string] `json:"due_date,omitempty"`
	ValidUntil    *Field[string] `json:"valid_until,omitempty"`
	TermMonths    *Field[int]    `json:"term_months,omitempty"`
}

type wireExtraction struct {
	Model       string     `json:"model"`
	Confidence  float64    `json:"confidence"`
	Kind        string     `json:"kind,omitempty"`
	Fields      wireFields `json:"fields"`
	LineItems   []LineItem `json:"line_items"`
	Flags       []Flag     `json:"flags"`
	NeedsReview bool       `json:"needs_review"`
	Demo        bool       `json:"demo,omitempty"`
	FileSHA256  string     `json:"file_sha256,omitempty"`
}

func (e Extraction) MarshalJSON() ([]byte, error) {
	w := wireExtraction{Model: e.Model, Confidence: e.Confidence, Kind: e.Kind, LineItems: e.LineItems, Flags: e.Flags,
		NeedsReview: e.NeedsReview, Demo: e.Demo, FileSHA256: e.FileSHA256,
		Fields: wireFields{e.Supplier, e.Amount, e.InvoiceNumber, e.PORef, e.IssueDate, e.DueDate, e.ValidUntil, e.TermMonths}}
	if w.LineItems == nil {
		w.LineItems = []LineItem{}
	}
	if w.Flags == nil {
		w.Flags = []Flag{}
	}
	return json.Marshal(w)
}

func (e *Extraction) UnmarshalJSON(b []byte) error {
	var w wireExtraction
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	f := w.Fields
	*e = Extraction{Model: w.Model, Confidence: w.Confidence, Kind: w.Kind, Supplier: f.Supplier, Amount: f.Amount,
		InvoiceNumber: f.InvoiceNumber, PORef: f.PORef, IssueDate: f.IssueDate, DueDate: f.DueDate, ValidUntil: f.ValidUntil,
		TermMonths: f.TermMonths, LineItems: w.LineItems, Flags: w.Flags, NeedsReview: w.NeedsReview, Demo: w.Demo, FileSHA256: w.FileSHA256}
	return nil
}

func (e *Extraction) HasFlag(code string) bool {
	for _, f := range e.Flags {
		if f.Code == code {
			return true
		}
	}
	return false
}

// SupplierName, AmountMinor and Date helpers keep nil checks out of callers.
func (e *Extraction) SupplierName() string {
	if e == nil || e.Supplier == nil {
		return ""
	}
	return e.Supplier.Value
}

func (e *Extraction) Total() Money {
	if e == nil || e.Amount == nil {
		return Money{}
	}
	return e.Amount.Value
}

func parseDate(f *Field[string]) (time.Time, bool) {
	if f == nil {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", f.Value)
	return t, err == nil
}

// computeNeedsReview is true when a person must check the prefill before relying on it.
func (e *Extraction) computeNeedsReview() bool {
	if e.Confidence < LowConfidence || e.Amount == nil || e.Amount.Confidence < LowConfidence {
		return true
	}
	for _, f := range e.Flags {
		switch f.Code {
		case FlagInjectionSuspected, FlagUnreadableAmount, FlagUnknownCurrency, FlagTotalMismatch, FlagLowConfidence, FlagNegativeAmount:
			return true
		}
	}
	return false
}

type Extractor interface {
	// Extract reads a quote or invoice (PDF or image) and returns fields with per-field confidence.
	// The declared contentType is advisory: the type is sniffed from the bytes.
	Extract(ctx context.Context, content []byte, contentType, filename string) (*Extraction, error)
}

// Candidate is an approved or invoiced request an invoice may belong to.
type Candidate struct {
	RequestID   string
	Number      string
	Title       string
	Vendor      string
	Total       Money // approved total in request currency
	ApprovedAt  string
	Recurring   bool
	AlreadyPaid bool
	// Additive: reference and project context for matching.
	PORef      string
	Project    string // project or trip name
	ProjectKey string // project or trip code
}

// Matcher actions: proposals only. Nothing here pays, confirms or changes a request.
const (
	ActionProposeMatch    = "propose_match"    // looks like this request; a person confirms
	ActionProposeRevision = "propose_revision" // same supplier, invoice above the approved amount
	ActionReview          = "review"           // weak or ambiguous; a person decides
	ActionNone            = "no_match"
)

type Match struct {
	RequestID string   `json:"request_id"`
	Score     float64  `json:"score"` // 0..1
	Reasons   []string `json:"reasons"`
	Action    string   `json:"action"`
	// Signals is the per-signal breakdown behind Score (supplier, amount, reference, date, project).
	Signals map[string]float64 `json:"signals,omitempty"`
}

type Matcher interface {
	// Match ranks candidates for an extracted invoice, best first. Deterministic scoring; never auto-pays.
	Match(ctx context.Context, invoice *Extraction, candidates []Candidate) ([]Match, error)
}
