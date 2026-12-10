package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/workflow"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cover"
)

type ApproveInput struct {
	Comment      string `json:"comment"`
	RevisionHash string `json:"revision_hash"`
	OnBehalfOf   string `json:"on_behalf_of"`
	ConfirmHold  bool   `json:"confirm_hold"`
	LinkToken    string `json:"link_token"`
}

type RejectInput struct {
	Reason         string `json:"reason"`
	Preset         string `json:"preset"`
	RequestChanges bool   `json:"request_changes"`
	OnBehalfOf     string `json:"on_behalf_of"`
	LinkToken      string `json:"link_token"`
}

type stepRow struct {
	ID, RequestID, RevisionID, Kind, ApproverID, Status, EscalatedTo string
	Seq                                                              int
	Covers                                                           []string
}

func (a *App) loadStepRow(ctx context.Context, stepID string) (stepRow, error) {
	var s stepRow
	if !validUUID(stepID) {
		return s, NotFound("step")
	}
	err := a.Q(ctx).QueryRow(ctx, `SELECT id::text, request_id::text, revision_id::text, kind, approver_id::text, status, COALESCE(escalated_to::text,''), seq, covers_step_ids::text[]
FROM approval_steps WHERE id=$1`, stepID).Scan(&s.ID, &s.RequestID, &s.RevisionID, &s.Kind, &s.ApproverID, &s.Status, &s.EscalatedTo, &s.Seq, &s.Covers)
	if isNoRows(err) {
		return s, NotFound("step")
	}
	return s, err
}

func (a *App) stepRefs(ctx context.Context, revID string) ([]approval.StepRef, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT id::text, seq, kind, approver_id::text, status, COALESCE(escalated_to::text,'') FROM approval_steps WHERE revision_id=$1 ORDER BY seq`, revID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []approval.StepRef
	for rows.Next() {
		var s approval.StepRef
		var kind, status string
		if err := rows.Scan(&s.ID, &s.Seq, &kind, &s.ApproverID, &status, &s.EscalatedToID); err != nil {
			return nil, err
		}
		s.Kind, s.Status = approval.Kind(kind), approval.StepStatus(status)
		out = append(out, s)
	}
	return out, rows.Err()
}

// decideContext loads and checks everything an approve or reject needs, under the request lock.
type decideContext struct {
	r    reqRow
	rev  revRow
	step stepRow
	dec  approval.Decision
	pol  policyRow
}

func (a *App) prepareDecision(ctx context.Context, actor User, stepID string, ifMatch int, hash, linkToken string) (decideContext, error) {
	var d decideContext
	st, err := a.loadStepRow(ctx, stepID)
	if err != nil {
		return d, err
	}
	d.r, err = a.lockRequest(ctx, st.RequestID)
	if err != nil {
		return d, err
	}
	if err := a.checkVersion(d.r, ifMatch); err != nil {
		return d, err
	}
	d.step, err = a.loadStepRow(ctx, stepID) // reload under the lock
	if err != nil {
		return d, err
	}
	if d.step.RevisionID != d.r.CurrentRev {
		return d, Stale("stale_revision", "This approval belongs to an older version of the request")
	}
	d.rev, err = a.loadRevision(ctx, d.r.CurrentRev)
	if err != nil {
		return d, err
	}
	if hash != "" && hash != d.rev.Hash {
		return d, Stale("stale_revision", "The request changed after you opened it. Look at the new version before deciding.")
	}
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return d, err
	}
	ref, facts, err := cover.Facts(ctx, a.Q(ctx), actor.ID, d.step.ID, a.Clock.Now())
	if err != nil {
		return d, err
	}
	d.dec, err = approval.CanDecide(ref, facts)
	switch err {
	case nil:
	case approval.ErrSelfApproval:
		return d, problem(http.StatusForbidden, "self_approval", "Not allowed", "You raised this request, so you cannot approve it.")
	case approval.ErrNotApprover:
		return d, problem(http.StatusForbidden, "not_approver", "Not allowed", "This step is not yours to decide.")
	case approval.ErrPaysDelegate, approval.ErrOwnLine, approval.ErrOverCap:
		code, why := coverRefusal(err, facts, snap.Users[d.step.ApproverID].Name)
		return d, problem(http.StatusForbidden, code, "Not delegated", why)
	case approval.ErrStepNotActive:
		return d, Conflict("step_not_active", "This step is not waiting for a decision.")
	default:
		return d, err
	}
	if d.rev.CreatedBy == actor.ID {
		return d, problem(http.StatusForbidden, "self_approval", "Not allowed", "You made this revision, so you cannot approve it.")
	}
	if linkToken != "" {
		if err := a.consumeActionToken(ctx, linkToken, d.step, actor.ID); err != nil {
			return d, err
		}
	}
	d.pol = policyRow{Config: a.policyForRequest(ctx, d.r)}
	if d.r.PolicyVersion != nil {
		d.pol.Version = *d.r.PolicyVersion
	}
	return d, nil
}

func (a *App) Approve(ctx context.Context, actor User, stepID string, ifMatch int, in ApproveInput) (RequestDetail, error) {
	var reqID string
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		d, err := a.prepareDecision(ctx, actor, stepID, ifMatch, in.RevisionHash, in.LinkToken)
		if err != nil {
			return err
		}
		reqID = d.r.ID
		if d.rev.TotalUSD >= d.pol.Config.HoldToConfirmUSDMinor && !in.ConfirmHold {
			return Unprocessable("confirm_required", fmt.Sprintf("Amounts of %s or more need a press-and-hold confirmation.", money.FormatWhole(money.USD(d.pol.Config.HoldToConfirmUSDMinor))))
		}
		now := a.Clock.Now()
		refs, err := a.stepRefs(ctx, d.step.RevisionID)
		if err != nil {
			return err
		}
		more := approval.MoreSteps(refs, d.step.ID)
		res, err := workflow.Next(workflow.State(d.r.Status), workflow.ApproveStep, workflow.Facts{MoreStepsPending: more})
		if err != nil {
			return illegal(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='approved', decided_by=$2, on_behalf_of=NULLIF($3,'')::uuid, decided_at=$4, decided_revision_hash=$5, comment=NULLIF($6,'') WHERE id=$1`,
			d.step.ID, actor.ID, d.dec.OnBehalfOfID, now, d.rev.Hash, trimmed(in.Comment)); err != nil {
			return err
		}
		var next *stepInfo
		if more {
			for _, s := range refs {
				if s.Status == approval.Waiting && s.ID != d.step.ID {
					due := now.Add(time.Duration(d.pol.Config.EscalationHours) * time.Hour)
					if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='pending', activated_at=$2, due_at=$3 WHERE id=$1`, s.ID, now, due); err != nil {
						return err
					}
					next = &stepInfo{ID: s.ID, Step: approval.Step{Kind: s.Kind, Approver: approval.Person{ID: s.ApproverID}}}
					break
				}
			}
		}
		set := "status=$2, version=version+1, updated_at=$3"
		if res.To == workflow.Approved {
			if d.r.ReplacesID != "" {
				if err := a.replaceOld(ctx, tx, actor, d.r); err != nil {
					return err
				}
			}
			set += ", approved_at=$3, approved_revision_id=current_revision_id"
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET `+set+` WHERE id=$1`, d.r.ID, string(res.To), now); err != nil {
			return err
		}
		if res.To == workflow.Approved {
			if err := a.promoteRevision(ctx, tx, d.r, d.rev); err != nil {
				return err
			}
		}
		snap, err := a.Snapshot(ctx)
		if err != nil {
			return err
		}
		summary := fmt.Sprintf("%s approved %s", actor.Name, d.r.Number)
		if d.dec.OnBehalfOfID != "" {
			summary += " on behalf of " + snap.Users[d.dec.OnBehalfOfID].Name
		}
		if n := len(d.step.Covers); n > 0 {
			summary += fmt.Sprintf(" (one approval covers %d more step%s)", n, plural(n))
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), OnBehalfOfID: d.dec.OnBehalfOfID, Action: "step.approved", EntityType: "approval_step", EntityID: d.step.ID, RequestID: d.r.ID,
			Summary: summary, Data: map[string]any{"step_kind": d.step.Kind, "seq": d.step.Seq, "revision_hash": d.rev.Hash, "covers": len(d.step.Covers), "result": string(res.To), "comment": trimmed(in.Comment)}}); err != nil {
			return err
		}
		ref := a.requestRef(d.r, d.rev, actor.ID, d.dec.OnBehalfOfID, d.pol.Version)
		if err := a.emit(ctx, tx, cloudevent.StepApproved, d.r.ID, struct {
			cloudevent.RequestRef
			StepID  string   `json:"step_id"`
			Kind    string   `json:"kind"`
			Covered []string `json:"covered_step_ids"`
		}{ref, d.step.ID, d.step.Kind, d.step.Covers}); err != nil {
			return err
		}
		if res.To == workflow.Approved {
			if err := a.emit(ctx, tx, cloudevent.RequestApproved, d.r.ID, ref); err != nil {
				return err
			}
		}
		if next != nil {
			if err := a.emitStepActivated(ctx, tx, d.r, d.rev, *next, d.pol); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.afterDecision(ctx, actor, reqID)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// promoteRevision makes the revision that was just approved the one every total counts.
func (a *App) promoteRevision(ctx context.Context, tx pgx.Tx, r reqRow, rev revRow) error {
	if r.ApprovedRev != "" && r.ApprovedRev != rev.ID {
		if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='superseded' WHERE id=$1`, r.ApprovedRev); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='current' WHERE id=$1`, rev.ID); err != nil {
		return err
	}
	return a.recordApprovalRate(ctx, tx, rev)
}

// recordApprovalRate stores the exchange rate on the day a revision was approved. It is information for Finance:
// the amounts that routing and totals use stay at the submission rate. A missing rate never blocks an approval.
func (a *App) recordApprovalRate(ctx context.Context, tx pgx.Tx, rev revRow) error {
	now := a.Clock.Now()
	rate, _, err := a.fxRate(ctx, rev.Currency, now)
	fallback := err != nil
	if fallback {
		rate, err = money.ParseRate(rev.FxRate)
		if err != nil {
			return nil
		}
	}
	total, err := approval.TotalCommitment(rev.AmountMinor, rev.PerMonth, rev.Term)
	if err != nil {
		return nil
	}
	amt, err1 := rate.ToUSD(money.Money{Amount: rev.AmountMinor, Currency: rev.Currency})
	tot, err2 := rate.ToUSD(money.Money{Amount: total, Currency: rev.Currency})
	if err1 != nil || err2 != nil {
		return nil
	}
	_, err = tx.Exec(ctx, `UPDATE request_revisions SET approval_fx_rate=$2::numeric, approval_amount_usd_minor=$3, approval_total_usd_minor=$4, approval_fx_at=$5, approval_fx_fallback=$6 WHERE id=$1`,
		rev.ID, rate.Decimal(), amt.Amount, tot.Amount, now, fallback)
	return err
}

func (a *App) Reject(ctx context.Context, actor User, stepID string, ifMatch int, in RejectInput) (RequestDetail, error) {
	if err := approval.RequireReason(in.Reason); err != nil {
		return RequestDetail{}, problem(http.StatusUnprocessableEntity, "reason_required", "A reason is required", "Say why, so the person knows what to change.")
	}
	var reqID string
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		d, err := a.prepareDecision(ctx, actor, stepID, ifMatch, "", in.LinkToken)
		if err != nil {
			return err
		}
		reqID = d.r.ID
		cmd := workflow.Reject
		if in.RequestChanges {
			cmd = workflow.RequestChanges
		}
		res, err := workflow.Next(workflow.State(d.r.Status), cmd, workflow.Facts{})
		if err != nil {
			return illegal(err)
		}
		now := a.Clock.Now()
		reason := trimmed(in.Reason)
		stepStatus := "rejected"
		if in.RequestChanges {
			stepStatus = "superseded"
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status=$2, decided_by=$3, on_behalf_of=NULLIF($4,'')::uuid, decided_at=$5, decision_reason=$6, decided_revision_hash=$7 WHERE id=$1`,
			d.step.ID, stepStatus, actor.ID, d.dec.OnBehalfOfID, now, reason, d.rev.Hash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='superseded' WHERE revision_id=$1 AND status IN ('waiting','pending')`, d.step.RevisionID); err != nil {
			return err
		}
		set := "status=$2, version=version+1, updated_at=$3"
		args := []any{d.r.ID, string(res.To), now}
		switch {
		case in.RequestChanges:
		case res.To == workflow.Rejected:
			set += ", rejection_reason=$4"
			args = append(args, reason)
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET `+set+` WHERE id=$1`, args...); err != nil {
			return err
		}
		if in.RequestChanges {
			if _, err := tx.Exec(ctx, `INSERT INTO comments (id, request_id, author_id, body) VALUES ($1,$2,$3,$4)`, newID(), d.r.ID, actor.ID, "Changes requested: "+reason); err != nil {
				return err
			}
		}
		verb, action, evType := "rejected", "step.rejected", cloudevent.StepRejected
		if in.RequestChanges {
			verb, action, evType = "asked for changes on", "step.changes_requested", cloudevent.ChangesRequested
		}
		summary := fmt.Sprintf("%s %s %s: %s", actor.Name, verb, d.r.Number, reason)
		if d.dec.OnBehalfOfID != "" {
			snap, _ := a.Snapshot(ctx)
			summary = fmt.Sprintf("%s %s %s on behalf of %s: %s", actor.Name, verb, d.r.Number, snap.Users[d.dec.OnBehalfOfID].Name, reason)
		}
		if err := a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), OnBehalfOfID: d.dec.OnBehalfOfID, Action: action, EntityType: "approval_step", EntityID: d.step.ID, RequestID: d.r.ID,
			Summary: summary, Data: map[string]any{"reason": reason, "preset": in.Preset, "seq": d.step.Seq, "step_kind": d.step.Kind, "result": string(res.To)}}); err != nil {
			return err
		}
		ref := a.requestRef(d.r, d.rev, actor.ID, d.dec.OnBehalfOfID, d.pol.Version)
		return a.emit(ctx, tx, evType, d.r.ID, struct {
			cloudevent.RequestRef
			StepID string `json:"step_id"`
			Reason string `json:"reason"`
		}{ref, d.step.ID, reason})
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.afterDecision(ctx, actor, reqID)
}

// afterDecision answers a decision. Someone who decided in another's place may no longer read the request, because
// nothing there waits on that person any more: they get the outcome and none of the content.
func (a *App) afterDecision(ctx context.Context, actor User, id string) (RequestDetail, error) {
	ok, err := a.canViewRequest(ctx, actor, id)
	if err != nil {
		return RequestDetail{}, err
	}
	if ok {
		return a.GetRequest(ctx, actor, id)
	}
	d, err := a.loadDetail(ctx, actor, id)
	if err != nil {
		return RequestDetail{}, err
	}
	return withheld(d), nil
}

const withheldTitle = "Decision recorded"

func withheld(d RequestDetail) RequestDetail {
	zero := money.Money{Amount: 0, Currency: "USD"}
	out := RequestDetail{}
	out.ID, out.Number, out.Status, out.Version, out.Title = d.ID, d.Number, d.Status, d.Version, withheldTitle
	out.CreatedAt, out.SubmittedAt, out.UpdatedAt = d.CreatedAt, d.SubmittedAt, d.UpdatedAt
	out.Requester = d.Requester
	out.Requester.DisplayName, out.Requester.Title = "Withheld", ""
	out.Category = Category{ID: d.Category.ID, Code: "WITHHELD", Name: "Withheld"}
	out.Amount = zero
	out.Rail = Rail{Done: d.Rail.Done, Total: d.Rail.Total, Steps: []RailStep{}}
	out.Revision = Revision{ID: d.Revision.ID, RevNo: d.Revision.RevNo, Title: withheldTitle, Amount: zero, FxRate: "1", TermMonths: 1,
		CreatedAt: d.Revision.CreatedAt, CreatedBy: d.Revision.CreatedBy, Kind: d.Revision.Kind, Status: d.Revision.Status}
	out.Revisions, out.Steps, out.Comments, out.Attachments = []Revision{}, []Step{}, []Comment{}, []Attachment{}
	out.Timeline, out.Payments, out.InvoiceMatches, out.SplitRelated = []AuditEntry{}, []Payment{}, []InvoiceMatch{}, []RequestRef{}
	out.Recommendation = Recommendation{Verdict: "within_policy", Checks: []Check{}}
	out.Permissions = Permissions{WhyNot: map[string]string{}}
	return out
}

// OpenStep records that the approver saw the request (read receipt). The first read moves submitted to in_review.
func (a *App) OpenStep(ctx context.Context, actor User, stepID string) (RequestDetail, error) {
	var reqID string
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		st, err := a.loadStepRow(ctx, stepID)
		if err != nil {
			return err
		}
		r, err := a.lockRequest(ctx, st.RequestID)
		if err != nil {
			return err
		}
		reqID = r.ID
		ok, err := a.canViewRequest(ctx, actor, r.ID)
		if err != nil {
			return err
		}
		if !ok {
			return NotFound("request")
		}
		if st.Status != "pending" || (st.ApproverID != actor.ID && st.EscalatedTo != actor.ID) {
			return nil // viewing is fine; only the person holding the step leaves a receipt
		}
		now := a.Clock.Now()
		tag, err := tx.Exec(ctx, `UPDATE approval_steps SET read_at=$2 WHERE id=$1 AND read_at IS NULL`, st.ID, now)
		if err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `INSERT INTO read_receipts (request_id, user_id, via) VALUES ($1,$2,'explicit')
ON CONFLICT (request_id, user_id) DO UPDATE SET last_seen_at=now(), seen_count=read_receipts.seen_count+1`, r.ID, actor.ID)
		if tag.RowsAffected() == 0 {
			return nil
		}
		if res, err := workflow.Next(workflow.State(r.Status), workflow.Open, workflow.Facts{}); err == nil && res.To != workflow.State(r.Status) {
			if _, err := tx.Exec(ctx, `UPDATE requests SET status=$2, version=version+1, updated_at=$3 WHERE id=$1`, r.ID, string(res.To), now); err != nil {
				return err
			}
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "step.opened", EntityType: "approval_step", EntityID: st.ID, RequestID: r.ID,
			Summary: fmt.Sprintf("%s opened %s", actor.Name, r.Number), Data: map[string]any{"seq": st.Seq}})
	})
	if err != nil {
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, reqID)
}

// ----- email links -----

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

// IssueActionToken creates a single-use, revision-bound token for a step. Only its hash is stored.
// The notifier puts the raw value in the link; opening the link never acts.
func (a *App) IssueActionToken(ctx context.Context, stepID, intent string, ttl time.Duration) (string, error) {
	st, err := a.loadStepRow(ctx, stepID)
	if err != nil {
		return "", err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(buf)
	_, err = a.Q(ctx).Exec(ctx, `INSERT INTO action_tokens (token_hash, request_id, step_id, revision_id, user_id, intent, expires_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		hashToken(tok), st.RequestID, st.ID, st.RevisionID, st.ApproverID, intent, a.Clock.Now().Add(ttl))
	return tok, err
}

type tokenRow struct {
	RequestID, StepID, RevisionID, UserID, Intent string
	ExpiresAt                                     time.Time
	UsedAt                                        *time.Time
}

func gone(detail string) *Problem {
	return problem(http.StatusGone, "link_expired", "This link no longer works", detail)
}

func (a *App) loadToken(ctx context.Context, tok string) (tokenRow, error) {
	var t tokenRow
	err := a.Q(ctx).QueryRow(ctx, `SELECT request_id::text, step_id::text, revision_id::text, user_id::text, intent, expires_at, used_at FROM action_tokens WHERE token_hash=$1`, hashToken(tok)).
		Scan(&t.RequestID, &t.StepID, &t.RevisionID, &t.UserID, &t.Intent, &t.ExpiresAt, &t.UsedAt)
	if isNoRows(err) {
		return t, gone("The link is not recognised. Open the request from your approvals instead.")
	}
	return t, err
}

func (a *App) consumeActionToken(ctx context.Context, tok string, step stepRow, actorID string) error {
	t, err := a.loadToken(ctx, tok)
	if err != nil {
		return err
	}
	switch {
	case t.UsedAt != nil:
		return gone("This link was already used.")
	case !t.ExpiresAt.After(a.Clock.Now()):
		return gone("This link has expired.")
	case t.StepID != step.ID || t.RevisionID != step.RevisionID:
		return gone("The request changed since this link was sent. Open it again to see the new version.")
	case t.UserID != actorID && step.EscalatedTo != actorID:
		return Forbidden("This link was sent to someone else.")
	}
	tag, err := a.Q(ctx).Exec(ctx, `UPDATE action_tokens SET used_at=$2 WHERE token_hash=$1 AND used_at IS NULL`, hashToken(tok), a.Clock.Now())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return gone("This link was already used.")
	}
	return nil
}

// ResolveActionLink returns the approval card an email link points at. It changes nothing: mail scanners open links.
func (a *App) ResolveActionLink(ctx context.Context, actor User, tok string) (ApprovalCard, error) {
	t, err := a.loadToken(ctx, tok)
	if err != nil {
		return ApprovalCard{}, err
	}
	if t.UsedAt != nil {
		return ApprovalCard{}, gone("This link was already used.")
	}
	if !t.ExpiresAt.After(a.Clock.Now()) {
		return ApprovalCard{}, gone("This link has expired.")
	}
	st, err := a.loadStepRow(ctx, t.StepID)
	if err != nil {
		return ApprovalCard{}, err
	}
	if st.RevisionID != t.RevisionID {
		return ApprovalCard{}, gone("The request changed since this link was sent. Open it again to see the new version.")
	}
	if t.UserID != actor.ID && st.EscalatedTo != actor.ID {
		return ApprovalCard{}, Forbidden("This link was sent to someone else. Sign in as the person it was sent to.")
	}
	return a.approvalCard(ctx, actor, st.ID)
}

// ----- inbox -----

type ApprovalCard struct {
	Step           Step           `json:"step"`
	Request        RequestDetail  `json:"request"`
	Sentence       string         `json:"sentence"`
	Consequence    *string        `json:"consequence"`
	Recommendation Recommendation `json:"recommendation"`
	RequiresHold   bool           `json:"requires_hold"`
	OnBehalfOf     *UserRef       `json:"on_behalf_of"`
	AgeHours       float64        `json:"age_hours"`
	CanAct         bool           `json:"can_act"`
}

func (a *App) approvalCard(ctx context.Context, actor User, stepID string) (ApprovalCard, error) {
	st, err := a.loadStepRow(ctx, stepID)
	if err != nil {
		return ApprovalCard{}, err
	}
	det, err := a.GetRequest(ctx, actor, st.RequestID)
	if err != nil {
		return ApprovalCard{}, err
	}
	var card ApprovalCard
	card.Request = det
	card.Consequence = det.Consequence
	card.Recommendation = det.Recommendation
	for _, s := range det.Steps {
		if s.ID == stepID {
			card.Step = s
		}
	}
	card.Sentence = sentence(det)
	pol := a.policyForRequest(ctx, reqRow{PolicyVersion: det.PolicyVersion})
	card.RequiresHold = det.TotalUSDMinor >= pol.HoldToConfirmUSDMinor
	card.CanAct = det.Permissions.CanApproveStepID != nil && *det.Permissions.CanApproveStepID == stepID
	card.OnBehalfOf = det.Permissions.ActingFor
	if card.Step.ActivatedAt != nil {
		card.AgeHours = a.Clock.Now().Sub(*card.Step.ActivatedAt).Hours()
	}
	return card, nil
}

func sentence(d RequestDetail) string {
	s := fmt.Sprintf("%s asks for %s for %s", d.Requester.DisplayName, money.FormatWhole(d.Amount), d.Title)
	if d.Revision.TermMonths > 1 {
		s += fmt.Sprintf(", %d months", d.Revision.TermMonths)
	}
	if d.Project != nil {
		s += ", " + d.Project.Name
	}
	if d.Amount.Currency != "USD" {
		s += fmt.Sprintf(" (%s)", money.FormatWhole(money.USD(d.TotalUSDMinor)))
	}
	return s
}

// ListApprovals returns steps waiting for the person (and for those they cover), or what they decided recently.
func (a *App) ListApprovals(ctx context.Context, actor User, state string) ([]ApprovalCard, error) {
	var rows pgx.Rows
	var err error
	if state == "decided" {
		rows, err = a.Q(ctx).Query(ctx, `SELECT s.id::text FROM approval_steps s WHERE (s.decided_by=$1::uuid OR s.approver_id=$1::uuid) AND s.decided_at IS NOT NULL AND s.status IN ('approved','rejected') ORDER BY s.decided_at DESC LIMIT 30`, actor.ID)
	} else {
		hits, herr := a.covered(ctx, actor, "")
		if herr != nil {
			return nil, herr
		}
		steps := make([]string, len(hits))
		for i, h := range hits {
			steps[i] = h.StepID
		}
		rows, err = a.Q(ctx).Query(ctx, `SELECT s.id::text FROM approval_steps s JOIN requests r ON r.id=s.request_id AND r.current_revision_id=s.revision_id
 WHERE s.status='pending' AND r.status IN ('submitted','in_review') AND (s.approver_id=$1::uuid OR s.id = ANY($2::uuid[]))
 ORDER BY s.activated_at ASC NULLS LAST`, actor.ID, steps)
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	out := []ApprovalCard{}
	for _, id := range ids {
		c, err := a.approvalCard(ctx, actor, id)
		if err != nil {
			if p, ok := AsProblem(err); ok && p.Status == http.StatusNotFound {
				continue
			}
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// GetApprovalCard is one card by step id, for the confirm screen.
func (a *App) GetApprovalCard(ctx context.Context, actor User, stepID string) (ApprovalCard, error) {
	return a.approvalCard(ctx, actor, stepID)
}
