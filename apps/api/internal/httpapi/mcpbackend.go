package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/mcp"
)

// MCPBackend serves the MCP tools over the same service layer as REST: same visibility, same permission checks,
// same optimistic concurrency, same audit chain. Nothing here decides anything.
type MCPBackend struct {
	S *Server
}

var _ mcp.Backend = (*MCPBackend)(nil)
var _ mcp.Authenticator = (*MCPBackend)(nil)

func (b *MCPBackend) Authenticate(ctx context.Context, token string) (mcp.Principal, time.Time, error) {
	if b.S.Cfg.DevAuth && strings.HasPrefix(token, "dev:") {
		u, err := b.S.App.UserByEmail(ctx, strings.TrimPrefix(token, "dev:")+"@orvane.example")
		if err != nil || !u.Active {
			return mcp.Principal{}, time.Time{}, errors.New("unknown person")
		}
		return principalOf(u), time.Now().Add(time.Hour), nil
	}
	u, exp, err := b.S.Auth.UserFromBearerExp(ctx, token)
	if err != nil {
		return mcp.Principal{}, time.Time{}, err
	}
	return principalOf(u), exp, nil
}

func principalOf(u app.User) mcp.Principal {
	return mcp.Principal{UserID: u.ID, Email: u.Email, DisplayName: u.Name, Roles: u.Roles}
}

func (b *MCPBackend) user(ctx context.Context, p mcp.Principal) (app.User, error) {
	u, err := b.S.App.UserByID(ctx, p.UserID)
	if err != nil || !u.Active {
		return u, mcp.ErrForbidden
	}
	return u, nil
}

func mapErr(err error) error {
	var p *app.Problem
	if !errors.As(err, &p) {
		return err
	}
	switch p.Code {
	case "not_found":
		return mcp.ErrNotFound
	case "forbidden":
		return mcp.ErrForbidden
	case "self_approval":
		return mcp.ErrSelfApproval
	case "not_approver":
		return mcp.ErrNotApprover
	case "stale_version", "stale_revision":
		return mcp.ErrStale
	case "reason_required":
		return mcp.ErrReasonRequired
	case "step_not_active", "illegal_transition":
		return mcp.ErrInvalidState
	case "idempotency_conflict":
		return mcp.ErrIdempotencyClash
	}
	return fmt.Errorf("%s", p.Detail)
}

func (b *MCPBackend) resolve(ctx context.Context, idOrNumber string) (string, error) {
	idOrNumber = strings.TrimSpace(idOrNumber)
	if _, err := uuid.Parse(idOrNumber); err == nil {
		return idOrNumber, nil
	}
	var id string
	err := b.S.Pool.QueryRow(ctx, `SELECT id::text FROM requests WHERE upper(number)=upper($1)`, idOrNumber).Scan(&id)
	if err != nil {
		return "", mcp.ErrNotFound
	}
	return id, nil
}

func summaryOf(s app.RequestSummary, waiting bool) mcp.RequestSummary {
	out := mcp.RequestSummary{ID: s.ID, Number: s.Number, Title: s.Title, Status: s.Status, Category: s.Category.Name, Requester: s.Requester.DisplayName,
		Amount: mcp.Money{AmountMinor: s.Amount.Amount, Currency: s.Amount.Currency}, AmountUSDMinor: s.TotalUSDMinor, Sensitive: s.Sensitive, WaitingOnMe: waiting, Version: s.Version}
	if s.Project != nil {
		out.ProjectOrTrip = s.Project.Name
	}
	if s.SubmittedAt != nil {
		out.SubmittedAt = s.SubmittedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func (b *MCPBackend) PendingApprovals(ctx context.Context, p mcp.Principal, limit int) ([]mcp.RequestSummary, error) {
	u, err := b.user(ctx, p)
	if err != nil {
		return nil, err
	}
	page, err := b.S.App.ListRequests(ctx, u, app.ListFilter{Scope: "waiting_for_me", Limit: clampLimit(limit)})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]mcp.RequestSummary, 0, len(page.Items))
	for _, s := range page.Items {
		out = append(out, summaryOf(s, true))
	}
	return out, nil
}

func clampLimit(n int) int {
	if n <= 0 || n > 50 {
		return 20
	}
	return n
}

func (b *MCPBackend) GetRequest(ctx context.Context, p mcp.Principal, idOrNumber string) (*mcp.RequestDetail, error) {
	u, err := b.user(ctx, p)
	if err != nil {
		return nil, err
	}
	id, err := b.resolve(ctx, idOrNumber)
	if err != nil {
		return nil, err
	}
	d, err := b.S.App.GetRequest(ctx, u, id)
	if err != nil {
		return nil, mapErr(err) // a request you may not see is simply not found
	}
	out := &mcp.RequestDetail{RequestSummary: summaryOf(d.RequestSummary, d.Permissions.CanApproveStepID != nil), Description: d.Description, Revisions: len(d.Revisions), Steps: []mcp.Step{}}
	if d.Revision.NoQuoteReason != nil {
		out.NoQuote = *d.Revision.NoQuoteReason
	}
	for _, s := range d.Steps {
		if s.Superseded {
			continue
		}
		st := mcp.Step{Order: s.Seq, Label: s.Why, Approver: s.Approver.DisplayName, Status: s.Status}
		if s.OnBehalfOf != nil {
			st.OnBehalf = s.OnBehalfOf.DisplayName
		}
		out.Steps = append(out.Steps, st)
	}
	return out, nil
}

func (b *MCPBackend) SearchRequests(ctx context.Context, p mcp.Principal, q mcp.SearchQuery) ([]mcp.RequestSummary, error) {
	u, err := b.user(ctx, p)
	if err != nil {
		return nil, err
	}
	f := app.ListFilter{Q: q.Text, Limit: clampLimit(q.Limit)}
	if q.Status != "" {
		f.Statuses = []string{q.Status}
	}
	if q.MineOnly {
		f.Scope = "mine"
	}
	page, err := b.S.App.ListRequests(ctx, u, f)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]mcp.RequestSummary, 0, len(page.Items))
	for _, s := range page.Items {
		if q.Project != "" && (s.Project == nil || !strings.Contains(strings.ToLower(s.Project.Name+" "+s.Project.Code), strings.ToLower(q.Project))) {
			continue
		}
		out = append(out, summaryOf(s, false))
	}
	return out, nil
}

func (b *MCPBackend) SpendSummary(ctx context.Context, p mcp.Principal, groupBy string, f mcp.SpendFilter) (*mcp.SpendSummary, error) {
	u, err := b.user(ctx, p)
	if err != nil {
		return nil, err
	}
	var from, to *time.Time
	if t, err := time.Parse("2006-01-02", f.From); err == nil {
		from = &t
	}
	if t, err := time.Parse("2006-01-02", f.To); err == nil {
		to = &t
	}
	d, err := b.S.App.DashboardSummary(ctx, u, from, to, groupBy)
	if err != nil {
		return nil, mapErr(err)
	}
	out := &mcp.SpendSummary{GroupBy: groupBy, Rows: []mcp.SpendRow{}, AsOf: b.S.App.Clock.Now().UTC().Format(time.RFC3339)}
	for _, r := range d.Breakdown {
		if f.NameContains != "" && !strings.Contains(strings.ToLower(r.Label), strings.ToLower(f.NameContains)) {
			continue
		}
		row := mcp.SpendRow{Key: r.Key, Name: r.Label, Requests: r.Count, ApprovedUSD: r.ApprovedUSD, PendingUSD: r.PendingUSD, PaidUSD: r.PaidUSD}
		if r.BudgetUSD != nil {
			row.BudgetUSDMinor = *r.BudgetUSD
		}
		out.Rows = append(out.Rows, row)
		out.TotalUSD += r.ApprovedUSD
	}
	return out, nil
}

func (b *MCPBackend) PreviewDecision(ctx context.Context, p mcp.Principal, idOrNumber, decision string) (*mcp.DecisionPreview, error) {
	u, err := b.user(ctx, p)
	if err != nil {
		return nil, err
	}
	id, err := b.resolve(ctx, idOrNumber)
	if err != nil {
		return nil, err
	}
	d, err := b.S.App.GetRequest(ctx, u, id)
	if err != nil {
		return nil, mapErr(err)
	}
	pv := &mcp.DecisionPreview{Request: summaryOf(d.RequestSummary, d.Permissions.CanApproveStepID != nil), Decision: decision, Version: d.Version, RevisionHash: d.Revision.ContentHash}
	if d.Consequence != nil {
		pv.Consequence = *d.Consequence
	}
	pv.CanDecide = d.Permissions.CanApproveStepID != nil
	if !pv.CanDecide {
		pv.Blocker = "This request is not waiting for you."
		if w, ok := d.Permissions.WhyNot["can_approve"]; ok {
			pv.Blocker = w
		}
	}
	return pv, nil
}

type mcpReplay struct {
	Status    string `json:"status"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

// Decide acts once per confirmation nonce: the nonce is the idempotency key, kept in the same table as REST keys.
func (b *MCPBackend) Decide(ctx context.Context, p mcp.Principal, cmd mcp.DecisionCommand) (*mcp.DecisionResult, error) {
	u, err := b.user(ctx, p)
	if err != nil {
		return nil, err
	}
	id, err := b.resolve(ctx, cmd.RequestID)
	if err != nil {
		return nil, err
	}
	key := uuid.NewSHA1(uuid.NameSpaceOID, []byte("mcp:"+cmd.IdempotencyKey)).String()
	hash := fmt.Sprintf("%s|%s|%s|%d|%s", id, cmd.Decision, strings.TrimSpace(cmd.Reason), cmd.Version, cmd.RevisionHash)
	var res *mcp.DecisionResult
	err = b.S.App.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (key, actor_id, route, request_hash, state) VALUES ($1,$2,'MCP decide',$3,'running') ON CONFLICT (key, actor_id) DO NOTHING`, key, u.ID, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var storedHash string
			var body []byte
			if err := tx.QueryRow(ctx, `SELECT request_hash, response_body FROM idempotency_keys WHERE key=$1 AND actor_id=$2`, key, u.ID).Scan(&storedHash, &body); err != nil {
				return err
			}
			if storedHash != hash {
				return mcp.ErrIdempotencyClash
			}
			var r mcpReplay
			_ = json.Unmarshal(body, &r)
			res = &mcp.DecisionResult{RequestID: r.RequestID, Status: r.Status, Message: r.Message, Replayed: true}
			return nil
		}
		d, err := b.S.App.GetRequest(ctx, u, id)
		if err != nil {
			return mapErr(err)
		}
		if d.Permissions.CanApproveStepID == nil {
			return mcp.ErrNotApprover
		}
		step := *d.Permissions.CanApproveStepID
		note := "Decided through the MCP server"
		if cmd.Client != "" {
			note += " (" + cmd.Client + ")"
		}
		var out app.RequestDetail
		switch cmd.Decision {
		case "approve":
			out, err = b.S.App.Approve(ctx, u, step, cmd.Version, app.ApproveInput{Comment: note, RevisionHash: cmd.RevisionHash, ConfirmHold: true})
		case "reject":
			out, err = b.S.App.Reject(ctx, u, step, cmd.Version, app.RejectInput{Reason: cmd.Reason})
		default:
			return mcp.ErrInvalidState
		}
		if err != nil {
			return mapErr(err)
		}
		msg := fmt.Sprintf("%s is now %s.", out.Number, strings.ReplaceAll(out.Status, "_", " "))
		body, _ := json.Marshal(mcpReplay{Status: out.Status, Message: msg, RequestID: out.ID})
		if _, err := tx.Exec(ctx, `UPDATE idempotency_keys SET state='done', status_code=200, response_body=$3::jsonb WHERE key=$1 AND actor_id=$2`, key, u.ID, string(body)); err != nil {
			return err
		}
		res = &mcp.DecisionResult{RequestID: out.ID, Status: out.Status, Message: msg}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
