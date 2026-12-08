// Package ai is owned by lane C. The API (lane A) depends only on these interfaces.
// Implementations: claude (uses ANTHROPIC_API_KEY, model claude-sonnet-5-5) and disabled (returns ErrDisabled).
package ai

import (
	"context"
	"errors"
)

var ErrDisabled = errors.New("ai disabled: no ANTHROPIC_API_KEY")

type Money struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

type Field[T any] struct {
	Value      T       `json:"value"`
	Confidence float64 `json:"confidence"`
}

type LineItem struct {
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitMinor   int64   `json:"unit_minor"`
	TotalMinor  int64   `json:"total_minor"`
	Confidence  float64 `json:"confidence"`
}

// Extraction matches components/schemas/Extraction in packages/contract/openapi.yaml.
type Extraction struct {
	Model         string            `json:"model"`
	Confidence    float64           `json:"confidence"`
	Supplier      *Field[string]    `json:"supplier,omitempty"`
	Amount        *Field[Money]     `json:"amount,omitempty"`
	InvoiceNumber *Field[string]    `json:"invoice_number,omitempty"`
	IssueDate     *Field[string]    `json:"issue_date,omitempty"`
	DueDate       *Field[string]    `json:"due_date,omitempty"`
	TermMonths    *Field[int]       `json:"term_months,omitempty"`
	LineItems     []LineItem        `json:"line_items,omitempty"`
}

type Extractor interface {
	// Extract reads a quote or invoice (PDF or image) and returns fields with per-field confidence.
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
}

type Match struct {
	RequestID string   `json:"request_id"`
	Score     float64  `json:"score"` // 0..1
	Reasons   []string `json:"reasons"`
}

type Matcher interface {
	// Match ranks candidates for an extracted invoice. Deterministic scoring first (vendor, amount, currency, dates), model as tiebreak/explanation.
	Match(ctx context.Context, invoice *Extraction, candidates []Candidate) ([]Match, error)
}
