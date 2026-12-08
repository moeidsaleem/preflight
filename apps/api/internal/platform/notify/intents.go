package notify

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

// Intent is "tell this person this thing": one per recipient. Channels are derived from Kind/Teams.
type Intent struct {
	Kind        string
	RecipientID string
	RequestID   string
	StepID      string // when set the link carries a single-use confirm token for that step
	Msg         Message
	Teams       bool
}

const footerApproval = "You are an approver in Orvane's Preflight. This link opens a confirmation screen after sign-in. Nothing is approved until you confirm there."
const footerInfo = "Sent by Preflight, Orvane Group spend approvals."

var dubai = func() *time.Location {
	l, err := time.LoadLocation("Asia/Dubai")
	if err != nil {
		return time.FixedZone("GST", 4*3600)
	}
	return l
}()

func dubaiTime(t time.Time) string { return t.In(dubai).Format("Mon 2 Jan, 15:04") + " Dubai time" }

func (n *Notifier) intentsFor(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	switch ev.Type {
	case cloudevent.RequestSubmitted:
		return n.onSubmitted(ctx, ev)
	case cloudevent.StepActivated:
		return n.onStepActivated(ctx, ev)
	case cloudevent.StepApproved:
		return n.onStepApproved(ctx, ev)
	case cloudevent.StepRejected:
		return n.onRejected(ctx, ev)
	case cloudevent.ChangesRequested:
		return n.onChanges(ctx, ev)
	case cloudevent.AmountRevised:
		return n.onRevised(ctx, ev)
	case cloudevent.RequestApproved:
		return n.onApproved(ctx, ev)
	case cloudevent.InvoiceMatched:
		return n.onInvoiceMatched(ctx, ev)
	case cloudevent.PaymentRecorded:
		return n.onPaid(ctx, ev)
	case cloudevent.ApprovalOverdue:
		return n.onOverdue(ctx, ev)
	case cloudevent.DelegationStarted:
		return n.onDelegation(ctx, ev, false)
	case cloudevent.DelegationEnded:
		return n.onDelegation(ctx, ev, true)
	case cloudevent.UserDeprovisioned:
		return n.onDeprovisioned(ctx, ev)
	case cloudevent.RequestWithdrawn, cloudevent.RequestCancelled:
		return n.onEnded(ctx, ev)
	case cloudevent.RenewalRequestMade:
		return n.onRenewal(ctx, ev)
	}
	return nil, nil
}

func baseFacts(r ReqInfo) []Fact {
	f := []Fact{
		{Label: "Request", Value: r.Number, Mono: true},
		{Label: "Requested by", Value: r.RequesterName},
		{Label: "Amount", Value: r.Amount(), Mono: true},
	}
	if r.Currency != "USD" || r.TermMonths > 1 {
		f = append(f, Fact{Label: "Commitment (USD)", Value: r.TotalUSD(), Mono: true})
	}
	f = append(f, Fact{Label: "Category", Value: r.Category})
	if r.Project != "" {
		f = append(f, Fact{Label: "Project or trip", Value: r.Project})
	}
	return f
}

func (n *Notifier) onSubmitted(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.RequestRef
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	return []Intent{{Kind: "submitted", RecipientID: r.RequesterID, RequestID: r.ID, Msg: Message{
		Subject: fmt.Sprintf("Submitted: %s, %s", r.Number, r.Title), Preheader: "Your request is with its approvers.",
		Heading: "Your request is submitted", Lines: []string{"Your request is with its approvers. You will be told when each step is decided."},
		Facts: baseFacts(r), CTALabel: "View request", Footer: footerInfo}}}, nil
}

func (n *Notifier) onStepActivated(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.StepPayload
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	return n.approvalAsk(ctx, p, "approval_requested", "", ev.Time)
}

// approvalAsk builds the ask to the approver (and to anyone currently covering for them).
func (n *Notifier) approvalAsk(ctx context.Context, p cloudevent.StepPayload, kind, lead string, at time.Time) ([]Intent, error) {
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	seq, total, skind, err := n.look.stepPosition(ctx, p.StepID)
	if err != nil {
		return nil, err
	}
	badge := fmt.Sprintf("Step %d of %d · %s", seq, total, stepLabel(skind))
	recipients := []string{p.ApproverID}
	if cover, err := n.look.activeDelegates(ctx, p.ApproverID, n.now()); err == nil {
		recipients = append(recipients, cover...)
	}
	approver, _ := n.look.user(ctx, p.ApproverID)
	var out []Intent
	for _, rec := range recipients {
		lines := []string{r.Sentence()}
		if lead != "" {
			lines = append([]string{lead}, lines...)
		}
		if rec != p.ApproverID {
			lines = append(lines, fmt.Sprintf("You are covering for %s. Your decision is recorded on their behalf.", approver.Name))
		}
		if !p.DueAt.IsZero() {
			lines = append(lines, "Please decide by "+dubaiTime(p.DueAt)+".")
		}
		subject := fmt.Sprintf("Approval needed: %s, %s", r.Number, r.Amount())
		heading := "Your approval is needed"
		if kind == "reminder" {
			subject = fmt.Sprintf("Reminder: %s is waiting for you", r.Number)
			heading = "Still waiting for your decision"
		}
		out = append(out, Intent{Kind: kind, RecipientID: rec, RequestID: r.ID, StepID: p.StepID, Teams: true, Msg: Message{
			Subject: subject, Preheader: r.Sentence(), Heading: heading, Lines: lines, Facts: baseFacts(r), Badge: badge,
			CTALabel: "Review and decide", Footer: footerApproval}})
	}
	return out, nil
}

func (n *Notifier) onStepApproved(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.StepPayload
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	actor, _ := n.look.user(ctx, p.ActorID)
	who := actor.Name
	if p.OnBehalfOf != "" {
		if ob, err := n.look.user(ctx, p.OnBehalfOf); err == nil {
			who += " on behalf of " + ob.Name
		}
	}
	return []Intent{{Kind: "step_approved", RecipientID: r.RequesterID, RequestID: r.ID, Msg: Message{
		Subject: fmt.Sprintf("%s: %s step approved", r.Number, stepLabel(p.Kind)), Preheader: who + " approved " + r.Number,
		Heading: stepLabel(p.Kind) + " step approved", Lines: []string{who + " approved your request."},
		Facts: baseFacts(r), CTALabel: "View request", Footer: footerInfo}}}, nil
}

func (n *Notifier) onRejected(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.StepPayload
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	actor, _ := n.look.user(ctx, p.ActorID)
	return []Intent{{Kind: "rejected", RecipientID: r.RequesterID, RequestID: r.ID, Msg: Message{
		Subject: fmt.Sprintf("Not approved: %s, %s", r.Number, r.Title), Preheader: "Reason: " + p.Reason,
		Heading: "Your request was not approved", Lines: []string{actor.Name + " declined this request. Reason given:"},
		Reason: p.Reason, Facts: baseFacts(r), CTALabel: "View request", Footer: footerInfo}}}, nil
}

func (n *Notifier) onChanges(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p struct {
		cloudevent.RequestRef
		Reason string `json:"reason"`
	}
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	actor, _ := n.look.user(ctx, p.ActorID)
	return []Intent{{Kind: "changes_requested", RecipientID: r.RequesterID, RequestID: r.ID, Msg: Message{
		Subject: fmt.Sprintf("Changes requested: %s", r.Number), Preheader: p.Reason,
		Heading: "Changes are requested", Lines: []string{actor.Name + " asks you to change the request before it can be approved:"},
		Reason: p.Reason, Facts: baseFacts(r), CTALabel: "Edit request", Footer: footerInfo}}}, nil
}

func (n *Notifier) onRevised(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.RevisedPayload
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	facts := append(baseFacts(r), Fact{Label: "Change", Value: fmt.Sprintf("revision %d to %d, %+.1f%%", p.FromRev, p.ToRev, p.DeltaPct), Mono: true})
	switch p.Classification {
	case "within_tolerance":
		fin, err := n.look.usersWithRole(ctx, "finance")
		if err != nil {
			return nil, err
		}
		var out []Intent
		for _, id := range fin {
			out = append(out, Intent{Kind: "finance_ack", RecipientID: id, RequestID: r.ID, Msg: Message{
				Subject: fmt.Sprintf("Acknowledge revision: %s", r.Number), Preheader: "A small increase after approval needs Finance acknowledgement.",
				Heading: "A revision needs your acknowledgement", Lines: []string{"The amount rose within the approved tolerance. Finance acknowledgement is enough; approvers are not asked again."},
				Facts: facts, CTALabel: "Review revision", Footer: footerInfo}})
		}
		return out, nil
	case "above_tolerance":
		return []Intent{{Kind: "reapproval", RecipientID: r.RequesterID, RequestID: r.ID, Msg: Message{
			Subject: fmt.Sprintf("Approval runs again: %s", r.Number), Preheader: "The revision is above tolerance.",
			Heading: "Your revision goes back for approval", Lines: []string{"The new amount is above the approved tolerance, so the approval steps run again on the new revision."},
			Facts: facts, CTALabel: "View request", Footer: footerInfo}}}, nil
	}
	return nil, nil // decreases are recorded, nobody is asked
}

func (n *Notifier) onApproved(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.RequestRef
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	out := []Intent{{Kind: "approved", RecipientID: r.RequesterID, RequestID: r.ID, Msg: Message{
		Subject: fmt.Sprintf("Approved: %s, %s", r.Number, r.Amount()), Preheader: "You may proceed with this spend.",
		Heading: "Your request is approved", Lines: []string{"All steps are complete. You may proceed. Send the invoice to Finance when it arrives."},
		Facts: baseFacts(r), CTALabel: "View request", Footer: footerInfo}}}
	if r.Sensitive {
		return out, nil
	}
	fin, err := n.look.usersWithRole(ctx, "finance")
	if err != nil {
		return nil, err
	}
	for _, id := range fin {
		out = append(out, Intent{Kind: "approved_finance", RecipientID: id, RequestID: r.ID, Msg: Message{
			Subject: fmt.Sprintf("Approved, awaiting invoice: %s", r.Number), Preheader: r.Sentence(),
			Heading: "A request is approved", Lines: []string{r.Sentence(), "It will appear in the Finance queue until an invoice is attached."},
			Facts: baseFacts(r), CTALabel: "Open Finance queue", Footer: footerInfo}})
	}
	return out, nil
}

func (n *Notifier) onInvoiceMatched(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p struct {
		cloudevent.RequestRef
		Score float64 `json:"score"`
	}
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	fin, err := n.look.usersWithRole(ctx, "finance")
	if err != nil {
		return nil, err
	}
	var out []Intent
	for _, id := range fin {
		out = append(out, Intent{Kind: "invoice_matched", RecipientID: id, RequestID: r.ID, Msg: Message{
			Subject: fmt.Sprintf("Invoice matched to %s", r.Number), Preheader: fmt.Sprintf("Match score %.0f%%", p.Score*100),
			Heading: "An invoice matches a request", Lines: []string{fmt.Sprintf("The invoice reader matched an invoice to this request with a score of %.0f%%. Confirm or reject the match.", p.Score*100)},
			Facts: baseFacts(r), CTALabel: "Review match", Footer: footerInfo}})
	}
	return out, nil
}

func (n *Notifier) onPaid(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.PaymentPayload
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	facts := append(baseFacts(r), Fact{Label: "Invoice reference", Value: p.InvoiceRef, Mono: true})
	return []Intent{{Kind: "paid", RecipientID: r.RequesterID, RequestID: r.ID, Msg: Message{
		Subject: fmt.Sprintf("Paid: %s", r.Number), Preheader: "Finance recorded the payment.",
		Heading: "Payment recorded", Lines: []string{"Finance has recorded the payment for this request."},
		Facts: facts, CTALabel: "View request", Footer: footerInfo}}}, nil
}

func (n *Notifier) onOverdue(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.StepPayload
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	if p.Stage != "escalation" {
		return n.approvalAsk(ctx, p, "reminder", fmt.Sprintf("This request has been waiting %d hours for your decision.", p.HoursWaiting), ev.Time)
	}
	target := p.EscalateTo
	if target == "" {
		return nil, nil
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	approver, _ := n.look.user(ctx, p.ApproverID)
	role := map[int]string{2: "as the approver's manager or delegate", 3: "as COO"}[p.Level]
	if role == "" {
		role = "as escalation contact"
	}
	return []Intent{{Kind: "escalation", RecipientID: target, RequestID: r.ID, StepID: p.StepID, Teams: true, Msg: Message{
		Subject:   fmt.Sprintf("Escalation: %s has waited %d hours", r.Number, p.HoursWaiting),
		Preheader: fmt.Sprintf("%s has not decided yet.", approver.Name),
		Heading:   "An approval is overdue",
		Lines:     []string{fmt.Sprintf("%s has not decided this request after %d hours. You are asked %s.", approver.Name, p.HoursWaiting, role), r.Sentence()},
		Facts:     baseFacts(r), Badge: "Escalated", CTALabel: "Open request", Footer: footerApproval}}}, nil
}

func (n *Notifier) onDelegation(ctx context.Context, ev cloudevent.Event, ended bool) ([]Intent, error) {
	var p cloudevent.DelegationPayload
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	from, err := n.look.user(ctx, p.DelegatorID)
	if err != nil {
		return nil, err
	}
	to, err := n.look.user(ctx, p.DelegateID)
	if err != nil {
		return nil, err
	}
	window := fmt.Sprintf("%s to %s", fmtDate(p.StartsAt), fmtDate(p.EndsAt))
	facts := []Fact{{Label: "Covering for", Value: from.Name}, {Label: "Delegate", Value: to.Name}, {Label: "Dates", Value: window, Mono: true}}
	if ended {
		return []Intent{
			{Kind: "delegation_ended", RecipientID: p.DelegatorID, Msg: Message{Subject: "Delegation ended", Heading: "Your delegation has ended", Preheader: to.Name + " no longer covers for you",
				Lines: []string{to.Name + " no longer approves on your behalf. Approvals come back to you."}, Facts: facts, Footer: footerInfo}},
			{Kind: "delegation_ended", RecipientID: p.DelegateID, Msg: Message{Subject: "Delegation ended", Heading: "Your cover has ended", Preheader: "You no longer approve for " + from.Name,
				Lines: []string{"You no longer approve on behalf of " + from.Name + "."}, Facts: facts, Footer: footerInfo}},
		}, nil
	}
	return []Intent{
		{Kind: "delegation_started", RecipientID: p.DelegateID, Msg: Message{Subject: fmt.Sprintf("You cover for %s", from.Name), Heading: "You are covering for " + from.Name,
			Preheader: window, Lines: []string{from.Name + " named you to approve in their absence. Every decision you take is recorded as made on their behalf."}, Facts: facts, Footer: footerInfo}},
		{Kind: "delegation_started", RecipientID: p.DelegatorID, Msg: Message{Subject: "Delegation confirmed", Heading: "Your delegation is set",
			Preheader: window, Lines: []string{to.Name + " covers your approvals for the dates below. It ends on its own."}, Facts: facts, Footer: footerInfo}},
	}, nil
}

func fmtDate(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(dubai).Format("2 Jan 2006")
	}
	return strings.TrimSpace(s)
}

func (n *Notifier) onDeprovisioned(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.UserPayload
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	leaver, _ := n.look.user(ctx, p.UserID)
	var out []Intent
	byApprover := map[string][]cloudevent.Handover{}
	for _, h := range p.Handovers {
		byApprover[h.NewApproverID] = append(byApprover[h.NewApproverID], h)
	}
	for approver, hs := range byApprover {
		lines := []string{fmt.Sprintf("%s has left Orvane. %d pending approval(s) moved to you.", leaver.Name, len(hs))}
		for _, h := range hs {
			if r, err := n.look.request(ctx, h.RequestID); err == nil {
				lines = append(lines, r.Number+": "+r.Sentence())
			}
		}
		step := ""
		if len(hs) == 1 {
			step = hs[0].StepID
		}
		out = append(out, Intent{Kind: "handover", RecipientID: approver, StepID: step, RequestID: firstReq(hs), Teams: true, Msg: Message{
			Subject: fmt.Sprintf("Approvals handed to you: %d", len(hs)), Preheader: leaver.Name + " has left; approvals moved to you.",
			Heading: "Approvals handed over to you", Lines: lines, CTALabel: "Open approvals", Footer: footerApproval}})
	}
	if p.NewOwnerID != "" && p.HandedReqs > 0 {
		out = append(out, Intent{Kind: "handover_owner", RecipientID: p.NewOwnerID, Msg: Message{
			Subject: fmt.Sprintf("You now own %d open request(s)", p.HandedReqs), Preheader: leaver.Name + " has left.",
			Heading: "Open requests handed to you", Lines: []string{fmt.Sprintf("%s has left Orvane. %d of their open requests now have you as owner.", leaver.Name, p.HandedReqs)},
			CTALabel: "Open requests", Footer: footerInfo}})
	}
	return out, nil
}

func firstReq(hs []cloudevent.Handover) string {
	if len(hs) == 1 {
		return hs[0].RequestID
	}
	return ""
}

func (n *Notifier) onRenewal(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p struct {
		cloudevent.RequestRef
		RenewsRequestID string `json:"renews_request_id"`
		RenewalDate     string `json:"renewal_date"`
	}
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	return []Intent{{Kind: "renewal_due", RecipientID: r.RequesterID, RequestID: r.ID, Msg: Message{
		Subject: fmt.Sprintf("Renewal due: %s", r.Title), Preheader: "A renewal request is ready for you to review and submit.",
		Heading: "A renewal is coming up", Lines: []string{"This commitment renews on " + p.RenewalDate + ". A renewal request is ready as a draft. Check the amount and submit it before the renewal date."},
		Facts: baseFacts(r), CTALabel: "Open draft", Footer: footerInfo}}}, nil
}

// onEnded tells the requester, and the approver the request was waiting on, that it was withdrawn or cancelled.
func (n *Notifier) onEnded(ctx context.Context, ev cloudevent.Event) ([]Intent, error) {
	var p cloudevent.RequestRef
	if err := ev.Decode(&p); err != nil {
		return nil, err
	}
	r, err := n.look.request(ctx, p.RequestID)
	if err != nil {
		return nil, err
	}
	verb, kind := "withdrawn", "withdrawn"
	if ev.Type == cloudevent.RequestCancelled {
		verb, kind = "cancelled", "cancelled"
	}
	actor, _ := n.look.user(ctx, p.ActorID)
	by := actor.Name
	if by == "" {
		by = "Someone"
	}
	var approver string
	_ = n.Pool.QueryRow(ctx, `SELECT approver_id::text FROM approval_steps WHERE request_id = $1 AND activated_at IS NOT NULL AND status IN ('pending','superseded') ORDER BY activated_at DESC, seq DESC LIMIT 1`, r.ID).Scan(&approver)
	out := []Intent{{Kind: kind, RecipientID: r.RequesterID, RequestID: r.ID, Msg: Message{
		Subject: fmt.Sprintf("Request %s: %s", verb, r.Number), Preheader: by + " " + verb + " " + r.Number,
		Heading: "Your request was " + verb, Lines: []string{fmt.Sprintf("%s %s this request. No further approval is needed.", by, verb)},
		Facts: baseFacts(r), CTALabel: "View request", Footer: footerInfo}}}
	if approver != "" && approver != r.RequesterID {
		out = append(out, Intent{Kind: kind + "_approver", RecipientID: approver, RequestID: r.ID, Msg: Message{
			Subject: fmt.Sprintf("No decision needed: %s was %s", r.Number, verb), Preheader: r.Sentence(),
			Heading: "A request waiting for you was " + verb, Lines: []string{r.Sentence(), "It was " + verb + ". You do not need to decide it."},
			Facts: baseFacts(r), CTALabel: "View request", Footer: footerInfo}})
	}
	return out, nil
}
