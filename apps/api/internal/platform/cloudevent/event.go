// Package cloudevent defines the domain event envelope (CloudEvents 1.0, structured JSON)
// shared by the outbox, the bus and every consumer.
package cloudevent

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	SpecVersion = "1.0"
	Source      = "/preflight"
	TypePrefix  = "com.orvane.preflight."
)

// Event types (AsyncAPI names).
const (
	RequestSubmitted   = "com.orvane.preflight.request.submitted.v1"
	StepActivated      = "com.orvane.preflight.request.step_activated.v1"
	StepApproved       = "com.orvane.preflight.request.step_approved.v1"
	StepRejected       = "com.orvane.preflight.request.step_rejected.v1"
	ChangesRequested   = "com.orvane.preflight.request.changes_requested.v1"
	AmountRevised      = "com.orvane.preflight.request.amount_revised.v1"
	RequestApproved    = "com.orvane.preflight.request.approved.v1"
	InvoiceAttached    = "com.orvane.preflight.request.invoice_attached.v1"
	InvoiceMatched     = "com.orvane.preflight.request.invoice_matched.v1"
	PaymentRecorded    = "com.orvane.preflight.request.payment_recorded.v1"
	ApprovalOverdue    = "com.orvane.preflight.request.approval_overdue.v1"
	DelegationStarted  = "com.orvane.preflight.directory.delegation_started.v1"
	DelegationEnded    = "com.orvane.preflight.directory.delegation_ended.v1"
	UserProvisioned    = "com.orvane.preflight.directory.user_provisioned.v1"
	UserDeprovisioned  = "com.orvane.preflight.directory.user_deprovisioned.v1"
	RenewalRequestMade = "com.orvane.preflight.request.renewal_created.v1"
	RequestWithdrawn   = "com.orvane.preflight.request.withdrawn.v1"
	RequestCancelled   = "com.orvane.preflight.request.cancelled.v1"
	RequestClosed      = "com.orvane.preflight.request.closed.v1"
)

// RequestEventTypes are the events that concern one request (projector, SSE).
var RequestEventTypes = []string{
	RequestSubmitted, StepActivated, StepApproved, StepRejected, ChangesRequested, AmountRevised,
	RequestApproved, InvoiceAttached, InvoiceMatched, PaymentRecorded, ApprovalOverdue, RenewalRequestMade,
	RequestWithdrawn, RequestCancelled, RequestClosed,
}

// AllTypes is every type the platform consumes.
var AllTypes = append(append([]string{}, RequestEventTypes...),
	DelegationStarted, DelegationEnded, UserProvisioned, UserDeprovisioned)

// Event is the CloudEvent envelope. Data is kept raw: consumers are tolerant readers.
type Event struct {
	SpecVersion     string          `json:"specversion"`
	ID              string          `json:"id"`
	Type            string          `json:"type"`
	Source          string          `json:"source"`
	Subject         string          `json:"subject"`
	Time            time.Time       `json:"time"`
	DataContentType string          `json:"datacontenttype,omitempty"`
	Traceparent     string          `json:"traceparent,omitempty"`
	SchemaVersion   int             `json:"schemaversion,omitempty"`
	Seq             int64           `json:"-"` // outbox sequence, when known
	Data            json.RawMessage `json:"data"`
}

// New builds an event with a UUIDv7 id.
func New(typ, subject string, data any, traceparent string, at time.Time) (Event, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return Event{}, fmt.Errorf("marshal event data: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Event{}, err
	}
	return Event{
		SpecVersion: SpecVersion, ID: id.String(), Type: typ, Source: Source, Subject: subject,
		Time: at.UTC(), DataContentType: "application/json", Traceparent: traceparent, SchemaVersion: 1, Data: raw,
	}, nil
}

func (e Event) Validate() error {
	switch {
	case e.ID == "":
		return errors.New("event id missing")
	case e.Type == "":
		return errors.New("event type missing")
	case e.Subject == "":
		return errors.New("event subject missing")
	}
	if _, err := uuid.Parse(e.ID); err != nil {
		return fmt.Errorf("event id is not a uuid: %w", err)
	}
	return nil
}

func (e Event) Marshal() ([]byte, error) { return json.Marshal(e) }

func Unmarshal(b []byte) (Event, error) {
	var e Event
	if err := json.Unmarshal(b, &e); err != nil {
		return Event{}, err
	}
	return e, e.Validate()
}

// Decode unmarshals the data into v (unknown fields ignored: tolerant reader).
func (e Event) Decode(v any) error { return json.Unmarshal(e.Data, v) }

// NATSSubject maps a type and subject key to a JetStream subject:
// com.orvane.preflight.request.submitted.v1 + <request id> -> preflight.request.submitted.<request id>.
// The trailing key lets consumers order per request while filtering by type.
func NATSSubject(typ, key string) string {
	return "preflight." + TypeTail(typ) + "." + sanitizeToken(key)
}

// NATSFilter is the consumer filter for a type.
func NATSFilter(typ string) string { return "preflight." + TypeTail(typ) + ".>" }

// TypeTail strips the prefix and version: request.submitted.
func TypeTail(typ string) string {
	t := strings.TrimPrefix(typ, TypePrefix)
	if i := strings.LastIndex(t, ".v"); i > 0 {
		t = t[:i]
	}
	return t
}

// ShortName is the last element of the tail (submitted, step_approved).
func ShortName(typ string) string {
	t := TypeTail(typ)
	return t[strings.LastIndex(t, ".")+1:]
}

func sanitizeToken(s string) string {
	r := strings.NewReplacer(".", "_", " ", "_", "*", "_", ">", "_")
	return r.Replace(s)
}

// RequestRef is the common payload of request events (AsyncAPI RequestRef).
type RequestRef struct {
	RequestID     string `json:"request_id"`
	Number        string `json:"number"`
	RevisionID    string `json:"revision_id"`
	RevisionHash  string `json:"revision_hash"`
	ActorID       string `json:"actor_id"`
	OnBehalfOf    string `json:"on_behalf_of,omitempty"`
	TotalUSDMinor int64  `json:"total_usd_minor"`
	PolicyVersion int    `json:"policy_version"`
}

type StepPayload struct {
	RequestRef
	StepID     string    `json:"step_id"`
	Kind       string    `json:"kind"`
	ApproverID string    `json:"approver_id"`
	DueAt      time.Time `json:"due_at"`
	Reason     string    `json:"reason"`
	Stage      string    `json:"stage"` // ApprovalOverdue: reminder | escalation
	// Platform extensions on ApprovalOverdue (tolerant readers elsewhere):
	Level        int    `json:"level,omitempty"` // 1 reminder, 2 manager or delegate, 3 COO
	HoursWaiting int    `json:"hours_waiting,omitempty"`
	EscalateTo   string `json:"escalate_to,omitempty"`
}

type RevisedPayload struct {
	RequestRef
	FromRev        int     `json:"from_rev"`
	ToRev          int     `json:"to_rev"`
	Classification string  `json:"classification"`
	DeltaPct       float64 `json:"delta_pct"`
}

type PaymentPayload struct {
	RequestRef
	InvoiceRef   string `json:"invoice_ref"`
	PaidUSDMinor int64  `json:"paid_usd_minor"`
}

type DelegationPayload struct {
	DelegationID string `json:"delegation_id"`
	DelegatorID  string `json:"delegator_id"`
	DelegateID   string `json:"delegate_id"`
	StartsAt     string `json:"starts_at"`
	EndsAt       string `json:"ends_at"`
}

type UserPayload struct {
	UserID      string `json:"user_id"`
	ExternalID  string `json:"external_id"`
	NewOwnerID  string `json:"new_owner_id"`
	HandedSteps int    `json:"handed_over_steps"`
	HandedReqs  int    `json:"handed_over_requests"`
	// Handovers lists every pending step that moved, so the notifier can tell each new approver.
	Handovers []Handover `json:"handovers,omitempty"`
}

type Handover struct {
	StepID        string `json:"step_id"`
	RequestID     string `json:"request_id"`
	NewApproverID string `json:"new_approver_id"`
}
