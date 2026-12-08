// Package mcp serves Preflight over the Model Context Protocol (streamable HTTP at /mcp).
//
// It owns no business rules. Every tool calls Backend, which worker core implements over the same
// service layer the REST handlers use, so permission checks, visibility (sensitive requests),
// idempotency keys, optimistic concurrency and the audit chain are identical to the REST API.
// This package adds: bearer auth with the API's OIDC verifier, tool schemas, and the two-call
// confirmation flow for approve and reject.
package mcp

import (
	"context"
	"errors"
	"time"
)

// Principal is the signed-in person behind a bearer token, resolved by the API's OIDC verifier and
// user lookup. Nothing in a tool call can name another user.
type Principal struct {
	UserID      string
	Email       string
	DisplayName string
	Roles       []string
}

// Authenticator validates an OIDC access token with the same verifier the REST API uses and maps
// it to a Principal. It returns the token expiry.
type Authenticator interface {
	Authenticate(ctx context.Context, bearerToken string) (Principal, time.Time, error)
}

// Typed errors a Backend returns. Read tools treat ErrForbidden as ErrNotFound so the existence of
// a request you may not see is never revealed.
var (
	ErrNotFound         = errors.New("not found")
	ErrForbidden        = errors.New("forbidden")
	ErrNotApprover      = errors.New("not the current approver")
	ErrSelfApproval     = errors.New("self approval is not allowed")
	ErrStale            = errors.New("request changed since it was previewed")
	ErrReasonRequired   = errors.New("a reason is required")
	ErrInvalidState     = errors.New("request is not waiting for a decision")
	ErrIdempotencyClash = errors.New("idempotency key reused with a different request")
)

type Money struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

type RequestSummary struct {
	ID             string `json:"id"`
	Number         string `json:"number"`
	Title          string `json:"title"`
	Status         string `json:"status"`
	Category       string `json:"category,omitempty"`
	ProjectOrTrip  string `json:"project_or_trip,omitempty"`
	Department     string `json:"department,omitempty"`
	Requester      string `json:"requester,omitempty"`
	Amount         Money  `json:"amount"`
	AmountUSDMinor int64  `json:"amount_usd_minor"`
	Sensitive      bool   `json:"sensitive,omitempty"`
	SubmittedAt    string `json:"submitted_at,omitempty"`
	WaitingOnMe    bool   `json:"waiting_on_me,omitempty"`
	Version        int    `json:"version"`
}

type Step struct {
	Order    int    `json:"order"`
	Label    string `json:"label"`
	Approver string `json:"approver,omitempty"`
	Status   string `json:"status"`
	OnBehalf string `json:"on_behalf_of,omitempty"`
}

type RequestDetail struct {
	RequestSummary
	Description string `json:"description,omitempty"`
	Steps       []Step `json:"steps"`
	Revisions   int    `json:"revisions"`
	NoQuote     string `json:"no_quote_reason,omitempty"`
}

type SearchQuery struct {
	Text       string
	Status     string
	Project    string
	Department string
	MineOnly   bool
	Limit      int
}

type SpendFilter struct {
	NameContains string
	From, To     string // ISO dates, optional
}

type SpendRow struct {
	Key            string `json:"key"`
	Name           string `json:"name"`
	Requests       int    `json:"requests"`
	ApprovedUSD    int64  `json:"approved_usd_minor"`
	PendingUSD     int64  `json:"pending_usd_minor"`
	PaidUSD        int64  `json:"paid_usd_minor"`
	BudgetUSDMinor int64  `json:"budget_usd_minor,omitempty"`
}

type SpendSummary struct {
	GroupBy  string     `json:"group_by"`
	Rows     []SpendRow `json:"rows"`
	TotalUSD int64      `json:"total_approved_usd_minor"`
	AsOf     string     `json:"as_of"`
}

// DecisionPreview is what a person must see before approving or rejecting. Version and
// RevisionHash pin the decision to the exact revision shown.
type DecisionPreview struct {
	Request      RequestSummary
	Decision     string
	Version      int
	RevisionHash string
	Consequence  string // for example "Takes IT spend on Project Atlas to $84,200 of $90,000"
	CanDecide    bool
	Blocker      string // why not, when CanDecide is false
}

type DecisionCommand struct {
	RequestID      string
	Decision       string // approve | reject
	Reason         string
	IdempotencyKey string
	Version        int    // If-Match
	RevisionHash   string // the revision the decider saw
	Channel        string // always "mcp"; recorded in the audit row
	Client         string // MCP client name, recorded in the audit row
}

type DecisionResult struct {
	RequestID string
	Status    string // request status after the decision
	Message   string
	Replayed  bool // true when the idempotency key had already been used
}

// Backend is the service layer as seen from MCP. Every method acts as the Principal and must
// enforce the same rules as REST.
type Backend interface {
	PendingApprovals(ctx context.Context, p Principal, limit int) ([]RequestSummary, error)
	GetRequest(ctx context.Context, p Principal, idOrNumber string) (*RequestDetail, error)
	SearchRequests(ctx context.Context, p Principal, q SearchQuery) ([]RequestSummary, error)
	SpendSummary(ctx context.Context, p Principal, groupBy string, f SpendFilter) (*SpendSummary, error)
	PreviewDecision(ctx context.Context, p Principal, idOrNumber, decision string) (*DecisionPreview, error)
	Decide(ctx context.Context, p Principal, cmd DecisionCommand) (*DecisionResult, error)
}
