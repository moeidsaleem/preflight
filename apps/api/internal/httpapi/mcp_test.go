package httpapi_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/httpapi"
	"github.com/moeidsaleem/preflight/apps/api/internal/mcp"
)

func TestMCPBackend_ListApproveOnceAndPermissions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	b := &httpapi.MCPBackend{S: e.srv}
	d := e.newRequest("lucas.mbeki", nil)
	secret := e.newRequest("lucas.mbeki", func(m map[string]any) { m["title"] = "Private legal matter" })
	e.restrict(secret["id"].(string))

	em, _, err := b.Authenticate(ctx, "dev:emmanuel.kabila")
	require.NoError(t, err)
	hs, _, err := b.Authenticate(ctx, "dev:hassan.idris")
	require.NoError(t, err)
	_, _, err = b.Authenticate(ctx, "dev:nobody.here")
	require.Error(t, err)

	// my pending approvals
	pend, err := b.PendingApprovals(ctx, em, 20)
	require.NoError(t, err)
	require.Len(t, pend, 2)
	// permission denied for other people's data: a colleague cannot see the request, and the sensitive one does not exist for them
	_, err = b.GetRequest(ctx, hs, d["number"].(string))
	require.ErrorIs(t, err, mcp.ErrNotFound)
	_, err = b.GetRequest(ctx, hs, secret["id"].(string))
	require.ErrorIs(t, err, mcp.ErrNotFound)
	found, err := b.SearchRequests(ctx, hs, mcp.SearchQuery{Text: "legal"})
	require.NoError(t, err)
	require.Empty(t, found)

	// preview, then decide, then decide again with the same confirmation nonce
	pv, err := b.PreviewDecision(ctx, em, d["number"].(string), "approve")
	require.NoError(t, err)
	require.True(t, pv.CanDecide)
	cmd := mcp.DecisionCommand{RequestID: d["number"].(string), Decision: "approve", IdempotencyKey: "nonce-1", Version: pv.Version, RevisionHash: pv.RevisionHash, Channel: "mcp", Client: "test"}
	_, err = b.Decide(ctx, hs, cmd)
	require.ErrorIs(t, err, mcp.ErrNotFound, "someone who cannot even see it learns nothing")
	tom, _, _ := b.Authenticate(ctx, "dev:tom.becker")
	_, err = b.Decide(ctx, tom, cmd)
	require.ErrorIs(t, err, mcp.ErrNotApprover, "someone who can see it but is not the approver cannot decide")
	res, err := b.Decide(ctx, em, cmd)
	require.NoError(t, err)
	require.Equal(t, "approved", res.Status)
	again, err := b.Decide(ctx, em, cmd)
	require.NoError(t, err)
	require.True(t, again.Replayed)
	var n int
	require.NoError(t, e.app.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action='step.approved'`).Scan(&n))
	require.Equal(t, 1, n)
	cmd.IdempotencyKey = "nonce-1"
	cmd.Decision = "reject"
	cmd.Reason = "changed my mind"
	_, err = b.Decide(ctx, em, cmd)
	require.ErrorIs(t, err, mcp.ErrIdempotencyClash)

	// stale: approve the sensitive one with an old version
	_, err = b.Decide(ctx, em, mcp.DecisionCommand{RequestID: secret["id"].(string), Decision: "approve", IdempotencyKey: "nonce-2", Version: 1, RevisionHash: "x"})
	require.ErrorIs(t, err, mcp.ErrStale)
	// reject needs a reason
	_, err = b.Decide(ctx, em, mcp.DecisionCommand{RequestID: secret["id"].(string), Decision: "reject", IdempotencyKey: "nonce-3", Version: int(secret["version"].(float64))})
	require.ErrorIs(t, err, mcp.ErrReasonRequired)

	sp, err := b.SpendSummary(ctx, em, "category", mcp.SpendFilter{})
	require.NoError(t, err)
	require.NotEmpty(t, sp.Rows)
}
