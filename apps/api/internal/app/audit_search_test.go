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
	require.Positive(t, hits(admin, "acted on a restricted request"), "the redacted wording is what matches")
	require.Positive(t, hits("tom.becker", "zanzibar"), "an entitled viewer still finds it")
}

// One call reads at most MaxAuditRows rows, a text search pages on with `next`, and the CSV export is cut at its cap.
func TestAuditSearchAndExportAreCapped(t *testing.T) {
	w := newWorld(t)
	for i := 0; i < 30; i++ {
		_, err := w.pool.Exec(w.ctx, `INSERT INTO audit_log (action, entity_type, prev_hash, hash, summary) VALUES ('t.row','t','p','h', $1)`, "marker row "+map[bool]string{true: "odd", false: "even"}[i%2 == 1])
		require.NoError(t, err)
	}
	tom := w.user("tom.becker")

	p, err := w.app.SearchAudit(w.ctx, tom, app.AuditFilter{Limit: 5000})
	require.NoError(t, err)
	require.LessOrEqual(t, len(p.Items), app.MaxAuditRows+0, "a limit above the cap is cut to it")
	require.Equal(t, len(p.Items), p.Scanned)

	// a text search that matches little still reports how far it read and how to go on
	p, err = w.app.SearchAudit(w.ctx, tom, app.AuditFilter{Q: "marker row odd", Limit: 10})
	require.NoError(t, err)
	require.Len(t, p.Items, 10)
	require.NotNil(t, p.Next, "more matches exist than the page holds")
	require.GreaterOrEqual(t, p.Scanned, 10)
	p2, err := w.app.SearchAudit(w.ctx, tom, app.AuditFilter{Q: "marker row odd", Limit: 10, After: *p.Next})
	require.NoError(t, err)
	require.Len(t, p2.Items, 5, "15 odd rows in all: 10, then 5")
	require.Nil(t, p2.Next)

	prev := app.MaxExportRows
	t.Cleanup(func() { app.MaxExportRows = prev })
	rows, truncated, err := w.app.ExportAuditCSV(w.ctx, tom, app.AuditFilter{})
	require.NoError(t, err)
	require.False(t, truncated)
	require.Greater(t, len(rows), 30)
	app.MaxExportRows = 1 // any page read reaches the cap
	// make a second page exist: the cap applies between pages
	for i := 0; i < app.MaxAuditRows+5-30; i++ {
		_, err := w.pool.Exec(w.ctx, `INSERT INTO audit_log (action, entity_type, prev_hash, hash, summary) VALUES ('t.row','t','p','h','filler')`)
		require.NoError(t, err)
	}
	rows, truncated, err = w.app.ExportAuditCSV(w.ctx, tom, app.AuditFilter{})
	require.NoError(t, err)
	require.True(t, truncated, "more rows than one page: the export stops at the cap and says so")
	require.LessOrEqual(t, len(rows), app.MaxAuditRows+2)
}
