package app_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

// The audit search matches the text the viewer is shown. Matching the stored text would let an administrator, who
// may not read a sensitive request, probe for its number or title and learn from which rows come back.
func TestAuditSearchMatchesRedactedTextOnly(t *testing.T) {
	w := newWorld(t)
	d := w.raise("lucas.mbeki", "PRO", usd(900), func(in *app.RequestInput) { in.Sensitive = true; in.Title = "Quiet settlement for Mr Zanzibar" })
	var n int
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT count(*) FROM audit_log WHERE request_id=$1 AND summary ILIKE '%zanzibar%'`, d.ID).Scan(&n))
	require.Positive(t, n, "the stored summary carries the title, so a search on it is a probe")

	hits := func(who, q string) int {
		p, err := w.app.SearchAudit(w.ctx, w.user(who), app.AuditFilter{Q: q, Limit: 100})
		require.NoError(t, err)
		for _, it := range p.Items {
			require.Contains(t, strings.ToLower(it.Summary), strings.ToLower(q), "every hit matches the text that is shown")
		}
		return len(p.Items)
	}
	admin := "karim.saleh"
	require.True(t, w.user(admin).Has("admin") && !w.user(admin).Has("finance"))
	ok, err := w.app.GetRequest(w.ctx, w.user("tom.becker"), d.ID)
	require.NoError(t, err, "Finance is entitled to a sensitive request")
	require.Equal(t, d.ID, ok.ID)
	_, err = w.app.GetRequest(w.ctx, w.user(admin), d.ID)
	w.mustProblem(err, "not_found")

	require.Zero(t, hits(admin, "zanzibar"), "the administrator cannot probe for the title")
	require.Positive(t, hits(admin, "acted on a sensitive request"), "the redacted wording is what matches")
	require.Positive(t, hits("tom.becker", "zanzibar"), "an entitled viewer still finds it")
}
