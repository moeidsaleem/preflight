package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/policy"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/workflow"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cover"
)

const summaryCols = `f.id::text, f.number, f.title, f.status, r.version, f.requester_id::text, u.display_name, u.title,
 f.amount_minor, f.currency, f.total_usd_minor,
 c.id::text, c.code, c.name, c.is_it, COALESCE(c.requires_tag,''), c.active, c.sort,
 COALESCE(p.id::text,''), COALESCE(p.kind,''), COALESCE(p.code,''), COALESCE(p.name,''), COALESCE(p.status,''), p.budget_usd_minor,
 f.sensitive, r.created_at, r.submitted_at, f.vendor, f.split_flag, f.after_the_fact, f.recurring, COALESCE(f.department_id::text,''), COALESCE(f.site_id::text,''),
 f.approved_at, f.paid_at, f.paid_usd_minor, f.updated_at`

const summaryFrom = ` FROM request_facts f JOIN requests r ON r.id = f.id JOIN users u ON u.id = f.requester_id
 JOIN categories c ON c.id = f.category_id LEFT JOIN projects p ON p.id = f.project_id`

func scanSummary(row interface{ Scan(...any) error }) (RequestSummary, error) {
	var s RequestSummary
	var rt, pid, pkind, pcode, pname, pstatus string
	var budget *int64
	err := row.Scan(&s.ID, &s.Number, &s.Title, &s.Status, &s.Version, &s.Requester.ID, &s.Requester.DisplayName, &s.Requester.Title,
		&s.Amount.Amount, &s.Amount.Currency, &s.TotalUSDMinor,
		&s.Category.ID, &s.Category.Code, &s.Category.Name, &s.Category.IsIT, &rt, &s.Category.Active, &s.Category.Sort,
		&pid, &pkind, &pcode, &pname, &pstatus, &budget,
		&s.Sensitive, &s.CreatedAt, &s.SubmittedAt, &s.Vendor, &s.SplitFlag, &s.AfterTheFact, &s.Recurring, &s.DepartmentID, &s.SiteID,
		&s.ApprovedAt, &s.PaidAt, &s.PaidUSDMinor, &s.UpdatedAt)
	if err != nil {
		return s, err
	}
	if rt != "" {
		s.Category.RequiresTag = &rt
	}
	if pid != "" {
		s.Project = &Project{ID: pid, Kind: pkind, Code: pcode, Name: pname, Status: pstatus, BudgetUSDMinor: budget}
	}
	return s, nil
}

type ListFilter struct {
	Scope        string
	Statuses     []string
	CategoryID   string
	ProjectID    string
	DepartmentID string
	SiteID       string
	RequesterID  string
	Q            string
	MinUSD       *int64
	MaxUSD       *int64
	SplitOnly    bool
	AfterFact    bool
	After        string
	Limit        int
	ownRightOnly bool // lists inside totals pages: nothing that only cover opens
}

type RequestPage struct {
	Items []RequestSummary `json:"items"`
	Next  *string          `json:"next"`
	Total int              `json:"total"`
}

func (a *App) ListRequests(ctx context.Context, viewer User, f ListFilter) (RequestPage, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	args := []any{viewer.ID, a.Clock.Now()}
	add := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	vis := visibleSQL(viewerOf(viewer))
	var hits []cover.Hit
	if !f.ownRightOnly {
		var err error
		if hits, err = a.covered(ctx, viewer, ""); err != nil {
			return RequestPage{}, err
		}
		vis = readableSQL(viewerOf(viewer), hits)
	}
	where := []string{vis}
	switch f.Scope {
	case "mine":
		where = append(where, "(f.requester_id = $1::uuid OR f.owner_id = $1::uuid)")
	case "team":
		where = append(where, "f.requester_id <> $1::uuid AND pf_in_chain(f.requester_id, $1::uuid)")
	case "department":
		where = append(where, fmt.Sprintf(`(f.department_id = %s::uuid OR EXISTS (SELECT 1 FROM departments dp WHERE dp.id = f.department_id AND dp.head_user_id = $1::uuid))`, add(nullIfEmpty(viewer.DepartmentID))))
	case "waiting_for_me":
		mine := hits
		if f.ownRightOnly {
			mine = nil
		}
		steps := make([]string, len(mine))
		for i, h := range mine {
			steps[i] = h.StepID
		}
		where = append(where, `EXISTS (SELECT 1 FROM approval_steps s JOIN requests rr ON rr.id = s.request_id AND rr.current_revision_id = s.revision_id
           WHERE s.request_id = f.id AND s.status = 'pending' AND (s.approver_id = $1::uuid OR s.id = ANY(`+add(steps)+`::uuid[])))`)
	}
	if len(f.Statuses) > 0 {
		where = append(where, "f.status = ANY("+add(f.Statuses)+"::text[])")
	}
	if f.CategoryID != "" && validUUID(f.CategoryID) {
		where = append(where, "f.category_id = "+add(f.CategoryID)+"::uuid")
	}
	if f.ProjectID != "" && validUUID(f.ProjectID) {
		where = append(where, "f.project_id = "+add(f.ProjectID)+"::uuid")
	}
	if f.DepartmentID != "" && validUUID(f.DepartmentID) {
		where = append(where, "f.department_id = "+add(f.DepartmentID)+"::uuid")
	}
	if f.SiteID != "" && validUUID(f.SiteID) {
		where = append(where, "f.site_id = "+add(f.SiteID)+"::uuid")
	}
	if f.RequesterID != "" && validUUID(f.RequesterID) {
		where = append(where, "f.requester_id = "+add(f.RequesterID)+"::uuid")
	}
	if f.MinUSD != nil {
		where = append(where, "f.total_usd_minor >= "+add(*f.MinUSD))
	}
	if f.MaxUSD != nil {
		where = append(where, "f.total_usd_minor <= "+add(*f.MaxUSD))
	}
	if f.SplitOnly {
		where = append(where, "f.split_flag")
	}
	if f.AfterFact {
		where = append(where, "f.after_the_fact")
	}
	if q := trimmed(f.Q); q != "" {
		p := add("%" + likeEscape(strings.ToLower(q)) + "%")
		where = append(where, fmt.Sprintf(`(lower(f.title) LIKE %s OR lower(f.number) LIKE %s OR lower(f.vendor) LIKE %s OR lower(u.display_name) LIKE %s)`, p, p, p, p))
	}
	base := strings.Join(where, " AND ")
	var total int
	if err := a.Q(ctx).QueryRow(ctx, `SELECT count(*)`+summaryFrom+` WHERE `+base, args...).Scan(&total); err != nil {
		return RequestPage{}, err
	}
	if f.After != "" {
		if ts, id, ok := decodeCursor(f.After); ok {
			where = append(where, fmt.Sprintf("(f.updated_at, f.id) < (%s::timestamptz, %s::uuid)", add(ts), add(id)))
		}
	}
	q := `SELECT ` + summaryCols + summaryFrom + ` WHERE ` + strings.Join(where, " AND ") + fmt.Sprintf(` ORDER BY f.updated_at DESC, f.id DESC LIMIT %d`, f.Limit+1)
	rows, err := a.Q(ctx).Query(ctx, q, args...)
	if err != nil {
		return RequestPage{}, err
	}
	defer rows.Close()
	page := RequestPage{Items: []RequestSummary{}, Total: total}
	for rows.Next() {
		s, err := scanSummary(rows)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, s)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(page.Items) > f.Limit {
		page.Items = page.Items[:f.Limit]
		last := page.Items[len(page.Items)-1]
		c := encodeCursor(last.UpdatedAt, last.ID)
		page.Next = &c
	}
	if err := a.fillRails(ctx, page.Items); err != nil {
		return page, err
	}
	rows.Close()
	ids := make([]string, len(page.Items))
	for i, it := range page.Items {
		ids[i] = it.ID
	}
	if err := a.auditCoverReads(ctx, viewer, "list", ids...); err != nil {
		return RequestPage{}, err
	}
	return page, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func encodeCursor(t time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(t.UTC().Format(time.RFC3339Nano) + "|" + id))
}

func decodeCursor(s string) (time.Time, string, bool) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, "", false
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", false
	}
	t, err := time.Parse(time.RFC3339Nano, parts[0])
	return t, parts[1], err == nil && validUUID(parts[1])
}

// fillRails adds the Approval Rail (steps of the current revision) to each summary.
func (a *App) fillRails(ctx context.Context, items []RequestSummary) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	idx := map[string]int{}
	for i, it := range items {
		ids[i] = it.ID
		idx[it.ID] = i
		items[i].Rail = Rail{Steps: []RailStep{}}
	}
	rows, err := a.Q(ctx).Query(ctx, `
SELECT s.request_id::text, s.seq, s.kind, s.status, s.approver_id::text, u.display_name, u.title, s.on_behalf_of IS NOT NULL
FROM approval_steps s JOIN requests r ON r.id = s.request_id AND r.current_revision_id = s.revision_id JOIN users u ON u.id = s.approver_id
WHERE s.request_id = ANY($1::uuid[]) ORDER BY s.request_id, s.seq`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var rid string
		var st RailStep
		if err := rows.Scan(&rid, &st.Seq, &st.Kind, &st.Status, &st.Approver.ID, &st.Approver.DisplayName, &st.Approver.Title, &st.OnBehalf); err != nil {
			return err
		}
		i := idx[rid]
		rl := &items[i].Rail
		rl.Steps = append(rl.Steps, st)
		rl.Total++
		if st.Status == "approved" || st.Status == "skipped" {
			rl.Done++
		}
		if st.Status == "pending" {
			n := st.Approver.DisplayName
			rl.Current = &n
		}
	}
	return rows.Err()
}

// GetRequest returns the full detail, or NotFound when the viewer may not see it (never Forbidden: existence is not leaked).
func (a *App) GetRequest(ctx context.Context, viewer User, id string) (RequestDetail, error) {
	if !validUUID(id) {
		return RequestDetail{}, NotFound("request")
	}
	ok, err := a.canViewRequest(ctx, viewer, id)
	if err != nil {
		return RequestDetail{}, err
	}
	if !ok {
		return RequestDetail{}, NotFound("request")
	}
	if err := a.auditCoverReads(ctx, viewer, "detail", id); err != nil {
		return RequestDetail{}, err
	}
	return a.loadDetail(ctx, viewer, id)
}

func (a *App) loadDetail(ctx context.Context, viewer User, id string) (RequestDetail, error) {
	r, err := a.loadRequestRow(ctx, id)
	if err != nil {
		return RequestDetail{}, err
	}
	sum, err := scanSummary(a.Q(ctx).QueryRow(ctx, `SELECT `+summaryCols+summaryFrom+` WHERE f.id = $1`, id))
	if err != nil {
		return RequestDetail{}, err
	}
	one := []RequestSummary{sum}
	if err := a.fillRails(ctx, one); err != nil {
		return RequestDetail{}, err
	}
	d := RequestDetail{RequestSummary: one[0]}
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return d, err
	}
	revs, err := a.loadRevisions(ctx, id)
	if err != nil {
		return d, err
	}
	d.Revisions = make([]Revision, 0, len(revs))
	var curRev, apprRev revRow
	for _, rv := range revs {
		d.Revisions = append(d.Revisions, revisionDTO(rv, snap))
		if rv.ID == r.CurrentRev {
			curRev = rv
		}
		if rv.ID == r.ApprovedRev {
			apprRev = rv
		}
	}
	d.Revision = revisionDTO(curRev, snap)
	if r.ApprovedRev != "" {
		n := apprRev.RevNo
		d.ApprovedRevisionNo = &n
	}
	if curRev.ID != "" && curRev.ID != r.ApprovedRev && (curRev.Status == "pending_ack" || curRev.Status == "pending_approval") {
		pr := revisionDTO(curRev, snap)
		d.PendingRevision = &pr
		// the amount shown stays the locked one until the revision is accepted
		if apprRev.ID != "" {
			d.Amount, d.TotalUSDMinor = apprRev.Money(), apprRev.TotalUSD
		}
	}
	d.Description = curRev.Description
	d.PolicyVersion = r.PolicyVersion
	d.RenewalDate = dateStr(r.RenewalDate)
	d.NeedsBy = dateStr(r.NeededBy)
	if r.AfterTheFactReason != "" {
		d.AfterTheFactReason = &r.AfterTheFactReason
	}
	if r.RejectionReason != "" {
		d.RejectionReason = &r.RejectionReason
	}
	d.Steps, err = a.loadSteps(ctx, id, r.CurrentRev, snap)
	if err != nil {
		return d, err
	}
	if d.Comments, err = a.loadComments(ctx, id, snap); err != nil {
		return d, err
	}
	if d.Attachments, err = a.loadAttachments(ctx, id); err != nil {
		return d, err
	}
	if d.Payments, err = a.loadPayments(ctx, id, snap, apprRev); err != nil {
		return d, err
	}
	if d.InvoiceMatches, err = a.loadInvoiceMatches(ctx, id); err != nil {
		return d, err
	}
	d.SplitRelated = []RequestRef{}
	for _, rid := range r.SplitOf {
		if ref, ok := a.refVisible(ctx, viewer, rid); ok {
			d.SplitRelated = append(d.SplitRelated, ref)
		}
	}
	if r.RenewsID != "" {
		if ref, ok := a.refVisible(ctx, viewer, r.RenewsID); ok {
			d.RenewalOf = &ref
		}
	}
	if r.RenewalRequestID != "" {
		if ref, ok := a.refVisible(ctx, viewer, r.RenewalRequestID); ok {
			d.RenewalRequest = &ref
		}
	}
	if r.ReplacesID != "" {
		if ref, ok := a.refVisible(ctx, viewer, r.ReplacesID); ok {
			d.Replaces = &ref
		}
	}
	var followID string
	if err := a.Q(ctx).QueryRow(ctx, `SELECT id::text FROM requests WHERE replaces_request_id=$1 AND status NOT IN ('rejected','withdrawn') ORDER BY created_at DESC LIMIT 1`, id).Scan(&followID); err == nil {
		if ref, ok := a.refVisible(ctx, viewer, followID); ok {
			d.ReplacedBy = &ref
		}
	}
	if d.Timeline, err = a.requestTimeline(ctx, id, snap); err != nil {
		return d, err
	}
	d.Consequence = a.consequence(ctx, r, curRev, sum)
	d.Recommendation = a.recommend(ctx, r, curRev, sum)
	d.Permissions, err = a.permissions(ctx, viewer, r, curRev, d.Steps, snap)
	return d, err
}

func dateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

func (a *App) refVisible(ctx context.Context, viewer User, id string) (RequestRef, bool) {
	ok, err := a.inOwnRight(ctx, viewer, id)
	if err != nil || !ok {
		return RequestRef{}, false
	}
	var ref RequestRef
	err = a.Q(ctx).QueryRow(ctx, `SELECT id::text, number, title, status FROM request_facts WHERE id=$1`, id).Scan(&ref.ID, &ref.Number, &ref.Title, &ref.Status)
	return ref, err == nil
}

func revisionDTO(rv revRow, snap *Snapshot) Revision {
	out := Revision{ID: rv.ID, RevNo: rv.RevNo, Title: rv.Title, Description: rv.Description, Vendor: rv.Vendor, Amount: rv.Money(), AmountIsPerMonth: rv.PerMonth,
		FxRate: rv.FxRate, AmountUSDMinor: rv.AmountUSD, TotalUSDMinor: rv.TotalUSD, TermMonths: rv.Term, ChangeReason: rv.ChangeReason, CreatedBy: rv.CreatedBy,
		CreatedAt: rv.CreatedAt, ContentHash: rv.Hash, Kind: rv.Kind, Status: rv.Status, AckRequired: rv.AckRequired, AckAt: rv.AckAt,
		ApprovalFxRate: rv.ApprovalFxRate, ApprovalAmountUSDMinor: rv.ApprovalAmountUSD, ApprovalTotalUSDMinor: rv.ApprovalTotalUSD, ApprovalFxAt: rv.ApprovalFxAt, FxMonth: rv.FxMonth, ApprovalFxFallback: rv.ApprovalFxFallback}
	if rv.NoQuoteReason != "" {
		s := rv.NoQuoteReason
		out.NoQuoteReason = &s
	}
	if rv.QuoteID != "" {
		s := rv.QuoteID
		out.QuoteAttachment = &s
	}
	if rv.DeltaBps != nil {
		d := int(*rv.DeltaBps)
		out.DeltaBps = &d
	}
	if rv.AckBy != "" {
		r := snap.Ref(rv.AckBy)
		out.AckBy = &r
	}
	return out
}

func (a *App) loadSteps(ctx context.Context, requestID, currentRev string, snap *Snapshot) ([]Step, error) {
	rows, err := a.Q(ctx).Query(ctx, `
SELECT id::text, revision_id::text, seq, kind, approver_id::text, status, COALESCE(skip_reason,''), COALESCE(decided_by::text,''), COALESCE(on_behalf_of::text,''),
  decided_at, COALESCE(decision_reason,''), COALESCE(comment,''), covers_step_ids::text[], why, due_at, COALESCE(escalated_to::text,''), read_at, activated_at, COALESCE(substituted_for::text,'')
FROM approval_steps WHERE request_id=$1 ORDER BY (revision_id = $2::uuid) , seq`, requestID, nullIfEmpty(currentRev))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Step{}
	for rows.Next() {
		var s Step
		var appr, skip, by, onb, dr, cm, esc, sub string
		if err := rows.Scan(&s.ID, &s.RevisionID, &s.Seq, &s.Kind, &appr, &s.Status, &skip, &by, &onb, &s.DecidedAt, &dr, &cm, &s.CoversStepIDs, &s.Why, &s.DueAt, &esc, &s.ReadAt, &s.ActivatedAt, &sub); err != nil {
			return nil, err
		}
		s.Approver = snap.Ref(appr)
		setStr := func(v string) *string {
			if v == "" {
				return nil
			}
			return &v
		}
		setRef := func(id string) *UserRef {
			if id == "" {
				return nil
			}
			r := snap.Ref(id)
			return &r
		}
		s.SkipReason, s.DecisionReason, s.Comment = setStr(skip), setStr(dr), setStr(cm)
		s.DecidedBy, s.OnBehalfOf, s.EscalatedTo, s.SubstitutedFor = setRef(by), setRef(onb), setRef(esc), setRef(sub)
		if s.CoversStepIDs == nil {
			s.CoversStepIDs = []string{}
		}
		s.Superseded = s.Status == "superseded" || s.RevisionID != currentRev
		out = append(out, s)
	}
	return out, rows.Err()
}

func (a *App) loadComments(ctx context.Context, requestID string, snap *Snapshot) ([]Comment, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT id::text, author_id::text, body, created_at FROM comments WHERE request_id=$1 ORDER BY created_at, id`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Comment{}
	for rows.Next() {
		var c Comment
		var au string
		if err := rows.Scan(&c.ID, &au, &c.Body, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.Author = snap.Ref(au)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (a *App) loadAttachments(ctx context.Context, requestID string) ([]Attachment, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT id::text, request_id::text, kind, filename, content_type, size_bytes, sha256, extraction_status, extraction, created_at FROM attachments WHERE request_id=$1 ORDER BY created_at`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		var at Attachment
		var rid string
		var ex []byte
		if err := rows.Scan(&at.ID, &rid, &at.Kind, &at.Filename, &at.ContentType, &at.SizeBytes, &at.SHA256, &at.ExtractionStatus, &ex, &at.CreatedAt); err != nil {
			return nil, err
		}
		at.RequestID = &rid
		if len(ex) > 0 {
			at.Extraction = json.RawMessage(ex)
		}
		out = append(out, at)
	}
	return out, rows.Err()
}

func (a *App) loadPayments(ctx context.Context, requestID string, snap *Snapshot, approved revRow) ([]Payment, error) {
	rows, err := a.Q(ctx).Query(ctx, `
SELECT id::text, invoice_ref, invoice_amount_minor, invoice_currency, paid_amount_minor, paid_currency, paid_usd_minor, paid_at, COALESCE(recorded_by::text,''), created_at
FROM payments WHERE request_id=$1 ORDER BY created_at`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Payment{}
	for rows.Next() {
		var p Payment
		var ia, pa *int64
		var ic, pc *string
		var by string
		if err := rows.Scan(&p.ID, &p.InvoiceRef, &ia, &ic, &pa, &pc, &p.PaidUSDMinor, &p.PaidAt, &by, &p.CreatedAt); err != nil {
			return nil, err
		}
		if ia != nil && ic != nil {
			p.InvoiceAmount = &money.Money{Amount: *ia, Currency: *ic}
		}
		if pa != nil && pc != nil {
			p.PaidAmount = &money.Money{Amount: *pa, Currency: *pc}
			if approved.ID != "" && approved.Currency == *pc {
				v := *pa - approved.AmountMinor
				if approved.PerMonth && approved.Term > 1 {
					v = *pa - approved.AmountMinor*int64(approved.Term)
				}
				p.VarianceMinor = &v
				p.DiffersFromApproved = v != 0
			} else if approved.ID != "" {
				p.DiffersFromApproved = true
			}
		}
		if by != "" {
			r := snap.Ref(by)
			p.RecordedBy = &r
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (a *App) loadInvoiceMatches(ctx context.Context, requestID string) ([]InvoiceMatch, error) {
	rows, err := a.Q(ctx).Query(ctx, `
SELECT m.attachment_id::text, m.request_id::text, r.number, f.title, m.score::float8, m.reasons, m.status
FROM invoice_matches m JOIN requests r ON r.id=m.request_id JOIN request_facts f ON f.id=m.request_id WHERE m.request_id=$1 ORDER BY m.created_at`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InvoiceMatch{}
	for rows.Next() {
		var m InvoiceMatch
		var reasons []byte
		if err := rows.Scan(&m.AttachmentID, &m.RequestID, &m.RequestNumber, &m.Title, &m.Score, &reasons, &m.Status); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(reasons, &m.Reasons)
		if m.Reasons == nil {
			m.Reasons = []string{}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (a *App) requestTimeline(ctx context.Context, requestID string, snap *Snapshot) ([]AuditEntry, error) {
	return a.queryAudit(ctx, snap, `WHERE a.request_id = $1::uuid`, []any{requestID}, 500, true)
}

// consequence is the line next to Approve: what this does to the project or department total.
func (a *App) consequence(ctx context.Context, r reqRow, rev revRow, sum RequestSummary) *string {
	var s string
	if r.ProjectID != "" && sum.Project != nil {
		var committed int64
		_ = a.Q(ctx).QueryRow(ctx, `SELECT COALESCE(sum(total_usd_minor),0) FROM request_facts WHERE project_id=$1 AND id<>$2 AND status IN ('submitted','in_review','approved','revision_pending','invoiced','paid','closed')`, r.ProjectID, r.ID).Scan(&committed)
		after := committed + rev.TotalUSD
		subject := "spend"
		if sum.Category.IsIT {
			subject = "IT spend"
		}
		s = fmt.Sprintf("Takes %s on %s to %s", subject, sum.Project.Name, money.FormatWhole(money.USD(after)))
		if sum.Project.BudgetUSDMinor != nil && *sum.Project.BudgetUSDMinor > 0 {
			s += fmt.Sprintf(" of %s", strings.TrimPrefix(money.FormatWhole(money.USD(*sum.Project.BudgetUSDMinor)), "USD "))
		}
	} else if r.DepartmentID != "" {
		var committed int64
		var name string
		_ = a.Q(ctx).QueryRow(ctx, `SELECT COALESCE(sum(f.total_usd_minor),0), d.name FROM departments d LEFT JOIN request_facts f ON f.department_id=d.id AND f.id<>$2
          AND f.status IN ('submitted','in_review','approved','revision_pending','invoiced','paid','closed') AND date_part('year', f.submitted_at)=date_part('year', $3::timestamptz) WHERE d.id=$1 GROUP BY d.name`, r.DepartmentID, r.ID, a.Clock.Now()).Scan(&committed, &name)
		if name != "" {
			s = fmt.Sprintf("Takes %s spend this year to %s", name, money.FormatWhole(money.USD(committed+rev.TotalUSD)))
		}
	}
	if s == "" {
		return nil
	}
	return &s
}

func (a *App) recommend(ctx context.Context, r reqRow, rev revRow, sum RequestSummary) Recommendation {
	rec := Recommendation{Verdict: "within_policy", Checks: []Check{}}
	add := func(label string, ok bool, detail string) {
		rec.Checks = append(rec.Checks, Check{Label: label, OK: ok, Detail: detail})
	}
	if rev.QuoteID != "" {
		add("Quote attached", true, "")
	} else {
		add("Quote attached", trimmed(rev.NoQuoteReason) != "", "No quote: "+rev.NoQuoteReason)
	}
	add("Not part of a split purchase", !r.SplitFlag, "Similar requests from the same person in the last 30 days together reach the threshold")
	add("Spend not already made", !r.AfterTheFact, trimmed(r.AfterTheFactReason))
	if sum.Project != nil && sum.Project.BudgetUSDMinor != nil && *sum.Project.BudgetUSDMinor > 0 {
		var committed int64
		_ = a.Q(ctx).QueryRow(ctx, `SELECT COALESCE(sum(total_usd_minor),0) FROM request_facts WHERE project_id=$1 AND id<>$2 AND status IN ('submitted','in_review','approved','revision_pending','invoiced','paid','closed')`, r.ProjectID, r.ID).Scan(&committed)
		ok := committed+rev.TotalUSD <= *sum.Project.BudgetUSDMinor
		add("Within project budget", ok, fmt.Sprintf("%s of %s", money.FormatWhole(money.USD(committed+rev.TotalUSD)), money.FormatWhole(money.USD(*sum.Project.BudgetUSDMinor))))
	}
	for _, c := range rec.Checks {
		if !c.OK {
			rec.Verdict = "needs_attention"
		}
	}
	if r.SplitFlag || r.AfterTheFact {
		rec.Verdict = "flagged"
	}
	return rec
}

func (a *App) policyForRequest(ctx context.Context, r reqRow) policy.Config {
	if r.PolicyVersion != nil {
		if p, err := a.policyVersion(ctx, *r.PolicyVersion); err == nil {
			return p.Config
		}
	}
	if p, err := a.currentPolicy(ctx); err == nil {
		return p.Config
	}
	return policy.Defaults()
}

func (a *App) permissions(ctx context.Context, viewer User, r reqRow, rev revRow, steps []Step, snap *Snapshot) (Permissions, error) {
	p := Permissions{WhyNot: map[string]string{}}
	isReq := r.actsFor(viewer.ID)
	st := workflow.State(r.Status)
	can := func(c workflow.Command) bool { _, ok := workflow.Lookup(st, c); return ok }
	p.CanEdit = isReq && can(workflow.Edit)
	p.CanSubmit = isReq && can(workflow.Submit)
	p.CanWithdraw = isReq && can(workflow.Withdraw)
	p.CanRevise = isReq && can(workflow.Revise)
	p.CanCancel = (isReq || viewer.Has("finance")) && can(workflow.Cancel)
	p.CanComment = true
	if !isReq && can(workflow.Edit) {
		p.WhyNot["can_edit"] = "Only the person who raised this request can edit it"
	}
	for _, s := range steps {
		if s.Status != "pending" || s.Superseded {
			continue
		}
		ref, facts, err := cover.Facts(ctx, a.Q(ctx), viewer.ID, s.ID, a.Clock.Now())
		if err != nil {
			return p, err
		}
		dec, err := approval.CanDecide(ref, facts)
		if err == nil {
			id := s.ID
			p.CanApproveStepID = &id
			if dec.OnBehalfOfID != "" {
				u := snap.Ref(dec.OnBehalfOfID)
				p.ActingFor = &u
			}
			break
		}
		switch err {
		case approval.ErrPaysDelegate, approval.ErrOwnLine, approval.ErrOverCap:
			_, why := coverRefusal(err, facts, s.Approver.DisplayName)
			p.CoverBlockedReason = &why
		}
		if s.Approver.ID == viewer.ID || err == approval.ErrSelfApproval {
			p.WhyNot["can_approve"] = err.Error()
		}
	}
	notReq := !isReq
	p.CanFollowUp = isReq && can(workflow.Replace) && !a.hasOpenFollowUp(ctx, r.ID)
	p.CanRecordInvoice = viewer.Has("finance") && can(workflow.RecordInvoice)
	p.CanPay = viewer.Has("finance") && notReq && (st == workflow.Invoiced || st == workflow.Approved)
	p.CanClose = viewer.Has("finance") && can(workflow.Close)
	if viewer.Has("finance") && isReq && (st == workflow.Invoiced || st == workflow.Approved) {
		p.WhyNot["can_pay"] = approval.ErrPayerIsAsker.Error()
	}
	return p, nil
}
