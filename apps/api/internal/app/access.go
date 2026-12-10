package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/access"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cover"
)

func viewerOf(u User) access.Viewer { return access.Viewer{ID: u.ID, Roles: u.Roles} }

// visibleSQL is what the viewer sees in their own right, as a WHERE fragment over request_facts f. $1 is the viewer.
// Cover and escalation add nothing here: totals, cross-references and the audit log use this one.
func visibleSQL(v access.Viewer) string {
	finCoo := "false"
	if v.Has("finance") || v.Has("coo") {
		finCoo = "true"
	}
	broad := "false"
	if v.Has("admin") || v.Has("auditor") {
		broad = "true"
	}
	return fmt.Sprintf(`(
  f.requester_id = $1::uuid OR f.owner_id = $1::uuid
  OR (f.status <> 'draft' AND (EXISTS (SELECT 1 FROM approval_steps s WHERE s.request_id = f.id AND s.approver_id = $1::uuid)
  OR %s
  OR (NOT f.sensitive AND (%s OR pf_in_chain(f.requester_id, $1::uuid)
        OR EXISTS (SELECT 1 FROM departments dp WHERE dp.id = f.department_id AND dp.head_user_id = $1::uuid)))
  ))
  OR (false AND $2::timestamptz IS NULL)
)`, finCoo, broad)
}

// readableSQL adds, for direct reads, the requests with a step waiting on someone the viewer may decide for right now
// (platform/cover). Every read it allows that visibleSQL would not is audited. The ids come from our own database.
// Together they mirror domain/access.CanView; an integration test checks the two agree.
func readableSQL(v access.Viewer, covered []cover.Hit) string {
	ids := make([]string, 0, len(covered))
	for _, h := range covered {
		if validUUID(h.RequestID) {
			ids = append(ids, h.RequestID)
		}
	}
	return fmt.Sprintf(`(%s OR f.id = ANY('{%s}'::uuid[]))`, visibleSQL(v), strings.Join(ids, ","))
}

func (a *App) covered(ctx context.Context, v User, requestID string) ([]cover.Hit, error) {
	return cover.Waiting(ctx, a.Q(ctx), v.ID, requestID, a.Clock.Now())
}

// inOwnRight says whether the viewer may read the request without anything cover opens.
func (a *App) inOwnRight(ctx context.Context, v User, id string) (bool, error) {
	var ok bool
	err := a.Q(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM request_facts f WHERE f.id = $3::uuid AND `+visibleSQL(viewerOf(v))+`)`, v.ID, a.Clock.Now(), id).Scan(&ok)
	return ok, err
}

// canViewRequest answers for one direct read.
func (a *App) canViewRequest(ctx context.Context, v User, id string) (bool, error) {
	if ok, err := a.inOwnRight(ctx, v, id); err != nil || ok {
		return ok, err
	}
	hits, err := a.covered(ctx, v, id)
	return len(hits) > 0, err
}

// auditCoverReads records each of these requests that the viewer is reading only because they cover someone. Call it
// before handing out content: if the record cannot be written, nothing is returned.
func (a *App) auditCoverReads(ctx context.Context, viewer User, via string, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	hits, err := a.covered(ctx, viewer, "")
	if err != nil {
		return err
	}
	byID := map[string]cover.Hit{}
	for _, h := range hits {
		byID[h.RequestID] = h
	}
	var reads []cover.Hit
	for _, id := range ids {
		h, ok := byID[id]
		if !ok {
			continue
		}
		own, err := a.inOwnRight(ctx, viewer, id)
		if err != nil {
			return err
		}
		if !own {
			reads = append(reads, h)
		}
	}
	if len(reads) == 0 {
		return nil
	}
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return err
	}
	return a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		for _, h := range reads {
			if err := a.Audit(ctx, tx, AuditInput{ActorID: viewer.ID, ActorRole: primaryRole(viewer), OnBehalfOfID: h.ForID, Action: "request.read_on_behalf",
				EntityType: "request", EntityID: h.RequestID, RequestID: h.RequestID,
				Summary: fmt.Sprintf("%s read %s on behalf of %s", viewer.Name, h.Number, snap.Users[h.ForID].Name), Data: map[string]any{"via": via}}); err != nil {
				return err
			}
		}
		return nil
	})
}

// SubjectOf builds the domain Subject for tests.
func (a *App) SubjectOf(ctx context.Context, snap *Snapshot, r reqRow) (access.Subject, error) {
	s := access.Subject{RequesterID: r.RequesterID, OwnerID: r.OwnerID, Sensitive: r.Sensitive, Draft: r.Status == "draft", ManagerChain: snap.Chain(r.RequesterID)}
	if r.DepartmentID != "" {
		_ = a.Q(ctx).QueryRow(ctx, `SELECT COALESCE(head_user_id::text,'') FROM departments WHERE id=$1`, r.DepartmentID).Scan(&s.DeptHeadID)
	}
	refs, err := a.Q(ctx).Query(ctx, `SELECT DISTINCT approver_id::text FROM approval_steps WHERE request_id=$1`, r.ID)
	if err != nil {
		return s, err
	}
	for refs.Next() {
		var id string
		if err := refs.Scan(&id); err != nil {
			refs.Close()
			return s, err
		}
		s.ApproverIDs = append(s.ApproverIDs, id)
	}
	refs.Close()
	for id, u := range snap.Users {
		hits, err := a.covered(ctx, u, r.ID)
		if err != nil {
			return s, err
		}
		if len(hits) > 0 {
			s.CoverIDs = append(s.CoverIDs, id)
		}
	}
	return s, nil
}

// headOfFinance is the single lookup of platform/cover, as a person from the snapshot.
func (a *App) headOfFinance(ctx context.Context, snap *Snapshot) (User, bool, error) {
	id, err := cover.HeadOfFinance(ctx, a.Q(ctx))
	if err != nil || id == "" {
		return User{}, false, err
	}
	u, ok := snap.Users[id]
	return u, ok, nil
}

// coverRefusal says, to the person covering, why this one is not theirs to decide.
func coverRefusal(err error, f approval.Facts, approver string) (code, why string) {
	switch err {
	case approval.ErrPaysDelegate:
		return "delegate_pays_self", "This request pays you, so it waits for " + approver + "."
	case approval.ErrOwnLine:
		return "delegate_own_line", "This request is from your own reporting line, so it waits for " + approver + "."
	}
	why = fmt.Sprintf("Above the %s cover limit, so it waits for %s.", money.FormatWhole(money.USD(f.CapUSDMinor)), approver)
	if f.ApproverIsCOO {
		why = fmt.Sprintf("Above the %s cover limit: it waits for %s, or the Head of Finance decides.", money.FormatWhole(money.USD(f.CapUSDMinor)), approver)
	}
	return "delegate_over_cap", why
}

func likeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
