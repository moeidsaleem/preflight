package app

import (
	"encoding/json"
	"time"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
)

// These types are the JSON shapes of packages/contract/openapi.yaml. Additive fields are marked.

type Category struct {
	ID          string  `json:"id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	IsIT        bool    `json:"is_it"`
	RequiresTag *string `json:"requires_tag"`
	Active      bool    `json:"active"`
	Sort        int     `json:"sort"`
}

type Project struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"`
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	OwnerID        *string `json:"owner_id"`
	DepartmentID   *string `json:"department_id"`
	SiteID         *string `json:"site_id"`
	BudgetUSDMinor *int64  `json:"budget_usd_minor"`
	CommittedUSD   int64   `json:"committed_usd_minor"`
	ApprovedUSD    int64   `json:"approved_usd_minor"`
	PaidUSD        int64   `json:"paid_usd_minor"`
	PendingUSD     int64   `json:"pending_usd_minor"`
	RequestCount   int     `json:"request_count"`
	Travellers     int     `json:"travellers"`
	StartsOn       *string `json:"starts_on"`
	EndsOn         *string `json:"ends_on"`
	Status         string  `json:"status"`
}

type Rail struct {
	Done    int        `json:"done"`
	Total   int        `json:"total"`
	Current *string    `json:"current"`
	Steps   []RailStep `json:"steps,omitempty"` // additive
}

type RailStep struct {
	Seq      int     `json:"seq"`
	Kind     string  `json:"kind"`
	Status   string  `json:"status"`
	Approver UserRef `json:"approver"`
	OnBehalf bool    `json:"on_behalf"`
}

type RequestSummary struct {
	ID            string      `json:"id"`
	Number        string      `json:"number"`
	Title         string      `json:"title"`
	Status        string      `json:"status"`
	Version       int         `json:"version"`
	Requester     UserRef     `json:"requester"`
	Amount        money.Money `json:"amount"`
	TotalUSDMinor int64       `json:"total_usd_minor"`
	Category      Category    `json:"category"`
	Project       *Project    `json:"project"`
	Sensitive     bool        `json:"-"` // parked: enforced in visibility, shown nowhere
	Rail          Rail        `json:"rail"`
	CreatedAt     time.Time   `json:"created_at"`
	SubmittedAt   *time.Time  `json:"submitted_at"`
	// additive
	Vendor       string     `json:"vendor,omitempty"`
	SplitFlag    bool       `json:"split_flag"`
	AfterTheFact bool       `json:"after_the_fact"`
	Recurring    bool       `json:"recurring"`
	DepartmentID string     `json:"department_id,omitempty"`
	SiteID       string     `json:"site_id,omitempty"`
	ApprovedAt   *time.Time `json:"approved_at"`
	PaidAt       *time.Time `json:"paid_at"`
	PaidUSDMinor int64      `json:"paid_usd_minor"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Revision struct {
	ID               string      `json:"id"`
	RevNo            int         `json:"rev_no"`
	Title            string      `json:"title"`
	Description      string      `json:"description"`
	Vendor           string      `json:"vendor"`
	Amount           money.Money `json:"amount"`
	AmountIsPerMonth bool        `json:"amount_is_per_month"`
	FxRate           string      `json:"fx_rate"`
	AmountUSDMinor   int64       `json:"amount_usd_minor"`
	TotalUSDMinor    int64       `json:"total_usd_minor"`
	TermMonths       int         `json:"term_months"`
	NoQuoteReason    *string     `json:"no_quote_reason"`
	QuoteAttachment  *string     `json:"quote_attachment_id"`
	ChangeReason     string      `json:"change_reason"`
	CreatedBy        string      `json:"created_by"`
	CreatedAt        time.Time   `json:"created_at"`
	ContentHash      string      `json:"content_hash"`
	// additive
	Kind        string     `json:"kind"`
	Status      string     `json:"status"`
	DeltaBps    *int       `json:"delta_bps"`
	AckRequired bool       `json:"ack_required"`
	AckAt       *time.Time `json:"ack_at"`
	AckBy       *UserRef   `json:"ack_by"`
	// The rate on the day the revision was approved, beside the one locked at submission (fx_rate, amount_usd_minor,
	// total_usd_minor). Null until the revision is approved. Totals and thresholds always use the submission rate.
	ApprovalFxRate         *string    `json:"approval_fx_rate"`
	ApprovalAmountUSDMinor *int64     `json:"approval_amount_usd_minor"`
	ApprovalTotalUSDMinor  *int64     `json:"approval_total_usd_minor"`
	ApprovalFxAt           *time.Time `json:"approval_fx_at"`
	FxMonth                *string    `json:"fx_month"`             // "2026-11": the month-end rate locked on this revision
	ApprovalFxFallback     bool       `json:"approval_fx_fallback"` // no month-end rate on the day: approval_fx_rate repeats the submission rate
}

type Step struct {
	ID             string     `json:"id"`
	Seq            int        `json:"seq"`
	Kind           string     `json:"kind"`
	Approver       UserRef    `json:"approver"`
	Status         string     `json:"status"`
	SkipReason     *string    `json:"skip_reason"`
	DecidedBy      *UserRef   `json:"decided_by"`
	OnBehalfOf     *UserRef   `json:"on_behalf_of"`
	DecidedAt      *time.Time `json:"decided_at"`
	DecisionReason *string    `json:"decision_reason"`
	Comment        *string    `json:"comment"`
	CoversStepIDs  []string   `json:"covers_step_ids"`
	Why            string     `json:"why"`
	DueAt          *time.Time `json:"due_at"`
	EscalatedTo    *UserRef   `json:"escalated_to"`
	Superseded     bool       `json:"superseded"`
	// additive
	RevisionID     string     `json:"revision_id"`
	ReadAt         *time.Time `json:"read_at"`
	ActivatedAt    *time.Time `json:"activated_at"`
	SubstitutedFor *UserRef   `json:"substituted_for"`
}

type Comment struct {
	ID        string    `json:"id"`
	Author    UserRef   `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type Attachment struct {
	ID               string          `json:"id"`
	RequestID        *string         `json:"request_id"`
	Kind             string          `json:"kind"`
	Filename         string          `json:"filename"`
	ContentType      string          `json:"content_type"`
	SizeBytes        int64           `json:"size_bytes"`
	SHA256           string          `json:"sha256"`
	ExtractionStatus string          `json:"extraction_status"`
	Extraction       json.RawMessage `json:"extraction"`
	CreatedAt        time.Time       `json:"created_at"`
}

type Payment struct {
	ID            string       `json:"id"`
	InvoiceRef    string       `json:"invoice_ref"`
	InvoiceAmount *money.Money `json:"invoice_amount"`
	PaidAmount    *money.Money `json:"paid_amount"`
	PaidUSDMinor  *int64       `json:"paid_usd_minor"`
	PaidAt        *time.Time   `json:"paid_at"`
	RecordedBy    *UserRef     `json:"recorded_by"`
	CreatedAt     time.Time    `json:"created_at"`
	// additive
	DiffersFromApproved bool   `json:"differs_from_approved"`
	VarianceMinor       *int64 `json:"variance_minor"`
}

type Check struct {
	Label  string `json:"label"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

type Recommendation struct {
	Verdict string  `json:"verdict"`
	Checks  []Check `json:"checks"`
}

type Permissions struct {
	CanEdit            bool    `json:"can_edit"`
	CanSubmit          bool    `json:"can_submit"`
	CanWithdraw        bool    `json:"can_withdraw"`
	CanRevise          bool    `json:"can_revise"`
	CanApproveStepID   *string `json:"can_approve_step_id"`
	CanFollowUp        bool    `json:"can_follow_up"`
	CoverBlockedReason *string `json:"cover_blocked_reason"`
	CanPay             bool    `json:"can_pay"`
	// additive
	CanCancel        bool              `json:"can_cancel"`
	CanRecordInvoice bool              `json:"can_record_invoice"`
	CanClose         bool              `json:"can_close"`
	CanComment       bool              `json:"can_comment"`
	ActingFor        *UserRef          `json:"acting_for"`
	WhyNot           map[string]string `json:"why_not,omitempty"`
}

type AuditEntry struct {
	Seq        int64           `json:"seq"`
	TS         time.Time       `json:"ts"`
	Actor      *UserRef        `json:"actor"`
	ActorRole  *string         `json:"actor_role"`
	OnBehalfOf *UserRef        `json:"on_behalf_of"`
	Action     string          `json:"action"`
	EntityType string          `json:"entity_type"`
	EntityID   *string         `json:"entity_id"`
	RequestID  *string         `json:"request_id"`
	Data       json.RawMessage `json:"data"`
	PrevHash   string          `json:"prev_hash"`
	Hash       string          `json:"hash"`
	// additive
	Summary string `json:"summary"`
}

type InvoiceMatch struct {
	AttachmentID  string   `json:"attachment_id"`
	RequestID     string   `json:"request_id"`
	RequestNumber string   `json:"request_number"`
	Title         string   `json:"title"`
	Score         float64  `json:"score"`
	Reasons       []string `json:"reasons"`
	Status        string   `json:"status"`
}

// Request is components/schemas/Request; RequestDetail adds the collections.
type RequestDetail struct {
	RequestSummary
	Revision           Revision `json:"revision"`
	Description        string   `json:"description"`
	PolicyVersion      *int     `json:"policy_version"`
	RenewalDate        *string  `json:"renewal_date"`
	ApprovedRevisionNo *int     `json:"approved_revision_no"`
	// additive
	NeedsBy            *string      `json:"needed_by"`
	AfterTheFactReason *string      `json:"after_the_fact_reason"`
	RejectionReason    *string      `json:"rejection_reason"`
	SplitRelated       []RequestRef `json:"split_related"`
	RenewalOf          *RequestRef  `json:"renewal_of"`
	RenewalRequest     *RequestRef  `json:"renewal_request"`
	// A higher amount after approval is a new request: it replaces the old one once approved.
	Replaces        *RequestRef    `json:"replaces"`
	ReplacedBy      *RequestRef    `json:"replaced_by"`
	PendingRevision *Revision      `json:"pending_revision"`
	Steps           []Step         `json:"steps"`
	Revisions       []Revision     `json:"revisions"`
	Comments        []Comment      `json:"comments"`
	Attachments     []Attachment   `json:"attachments"`
	Payments        []Payment      `json:"payments"`
	InvoiceMatches  []InvoiceMatch `json:"invoice_matches"`
	Timeline        []AuditEntry   `json:"timeline"`
	Consequence     *string        `json:"consequence"`
	Recommendation  Recommendation `json:"recommendation"`
	Permissions     Permissions    `json:"permissions"`
}

type RequestRef struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Title  string `json:"title"`
	Status string `json:"status"`
}
