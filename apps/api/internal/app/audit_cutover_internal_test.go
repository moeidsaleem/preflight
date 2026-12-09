package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
)

const cutKey = "0123456789abcdef0123456789abcdef-cutover-key"

func newAuditApp(t *testing.T, cfg config.Config) *App {
	t.Helper()
	pool := dbtest.Pool(t)
	return New(pool, cfg, clock.NewFake(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)))
}

func (a *App) writeAudit(t *testing.T, n int, label string) {
	t.Helper()
	for i := 0; i < n; i++ {
		require.NoError(t, a.WithTx(context.Background(), func(ctx context.Context, tx pgx.Tx) error {
			return a.Audit(ctx, tx, AuditInput{Action: "test.event", EntityType: "test", Summary: label, Data: map[string]any{"i": i}})
		}))
	}
}

// rewriteUnkeyed does what the owner login could do: trigger off, every row rewritten as the old unkeyed chain with the
// summary of one row forged, every hash recomputed so the chain is internally consistent.
func rewriteUnkeyed(t *testing.T, a *App, forgeSeq int64) {
	t.Helper()
	ctx := context.Background()
	_, err := a.Pool.Exec(ctx, `ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update`)
	require.NoError(t, err)
	rows, err := a.Pool.Query(ctx, `SELECT seq, id::text, ts, COALESCE(actor_id::text,''), COALESCE(actor_role,''), COALESCE(on_behalf_of::text,''), action, entity_type,
 COALESCE(entity_id::text,''), COALESCE(request_id::text,''), summary, data::text FROM audit_log ORDER BY seq`)
	require.NoError(t, err)
	type fix struct {
		seq        int64
		prev, hash string
		summary    string
	}
	var fixes []fix
	prev := genesisHash
	for rows.Next() {
		var seq int64
		var ts time.Time
		var r canonicalRow
		var data string
		require.NoError(t, rows.Scan(&seq, &r.ID, &ts, &r.ActorID, &r.ActorRole, &r.OnBehalfOf, &r.Action, &r.EntityType, &r.EntityID, &r.RequestID, &r.Summary, &data))
		if seq == forgeSeq {
			r.Summary = "forged: nothing happened"
		}
		cj, err := canonicalJSON([]byte(data))
		require.NoError(t, err)
		r.TS, r.Data = tsString(ts), json.RawMessage(cj)
		h, err := chainHash(prev, r)
		require.NoError(t, err)
		fixes = append(fixes, fix{seq, prev, h, r.Summary})
		prev = h
	}
	rows.Close()
	for _, f := range fixes {
		_, err := a.Pool.Exec(ctx, `UPDATE audit_log SET summary=$2, prev_hash=$3, hash=$4, chain_version=1 WHERE seq=$1`, f.seq, f.summary, f.prev, f.hash)
		require.NoError(t, err)
	}
	_, err = a.Pool.Exec(ctx, `ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_update`)
	require.NoError(t, err)
}

// The downgrade: every row rewritten as the old unkeyed chain, forged content included. Before the cutover was held outside
// the database this verified; now an unkeyed row after the cutover is refused.
func TestWholeLogRewrittenAsUnkeyedChainIsRefused(t *testing.T) {
	a := newAuditApp(t, config.Config{AuditHMACKey: cutKey}) // keyed from the first row
	a.writeAudit(t, 4, "real")
	v, err := a.VerifyAudit(context.Background())
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
	require.EqualValues(t, 1, v.KeyedFromSeq)

	rewriteUnkeyed(t, a, 2)
	v, err = a.VerifyAudit(context.Background())
	require.NoError(t, err)
	require.False(t, v.OK, "the rewritten chain is internally consistent; only the cutover exposes it")
	require.EqualValues(t, 1, *v.FirstBadSeq)
	require.Contains(t, v.Message, "must be keyed")
}

// A real upgrade: unkeyed rows first, then keyed rows. The unkeyed rows verify below the cutover and not at or above it.
func TestUnkeyedRowsVerifyOnlyBelowTheCutover(t *testing.T) {
	ctx := context.Background()
	old := newAuditApp(t, config.Config{})
	old.writeAudit(t, 3, "before the key") // seq 1..3, version 1
	keyed := New(old.Pool, config.Config{AuditHMACKey: cutKey, AuditKeyedFromSeq: 4}, old.Clock)
	keyed.writeAudit(t, 2, "after the key") // seq 4..5, version 2

	v, err := keyed.VerifyAudit(ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
	require.EqualValues(t, 4, v.KeyedFromSeq)

	tooLate := New(old.Pool, config.Config{AuditHMACKey: cutKey, AuditKeyedFromSeq: 6}, old.Clock) // cutover past a keyed row
	v, err = tooLate.VerifyAudit(ctx)
	require.NoError(t, err)
	require.True(t, v.OK, "a later cutover only makes the check weaker, which is why it is held outside the database")
	tooEarly := New(old.Pool, config.Config{AuditHMACKey: cutKey, AuditKeyedFromSeq: 2}, old.Clock)
	v, err = tooEarly.VerifyAudit(ctx)
	require.NoError(t, err)
	require.False(t, v.OK)
	require.EqualValues(t, 2, *v.FirstBadSeq)
	unset := New(old.Pool, config.Config{AuditHMACKey: cutKey}, old.Clock) // a database with unkeyed rows and no recorded cutover
	v, err = unset.VerifyAudit(ctx)
	require.NoError(t, err)
	require.False(t, v.OK, "fails closed until the cutover is recorded")
}

// Anchors written to a file outside the database: the chain is compared against every one.
func TestVerifyComparesTheChainWithTheAnchorFile(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "audit", "anchors.jsonl")
	a := newAuditApp(t, config.Config{AuditHMACKey: cutKey, AuditAnchorFile: file})
	a.writeAudit(t, 3, "first day")
	v, err := a.VerifyAudit(ctx)
	require.NoError(t, err)
	require.True(t, v.OK)
	require.NoError(t, a.AppendAnchor(v, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)))
	a.writeAudit(t, 2, "second day")
	v, err = a.VerifyAudit(ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
	require.Equal(t, 1, v.AnchorsChecked)
	require.NoError(t, a.AppendAnchor(v, time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)))
	v, _ = a.VerifyAudit(ctx)
	require.Equal(t, 2, v.AnchorsChecked)
	good, err := os.ReadFile(file)
	require.NoError(t, err)

	t.Run("a line edited in the file", func(t *testing.T) {
		require.NoError(t, os.WriteFile(file, []byte(strings.Replace(string(good), `"seq":3`, `"seq":2`, 1)), 0o640))
		v, err := a.VerifyAudit(ctx)
		require.NoError(t, err)
		require.False(t, v.OK)
		require.Contains(t, v.Message, "anchor file")
	})
	require.NoError(t, os.WriteFile(file, good, 0o640))

	t.Run("rows removed after they were anchored", func(t *testing.T) {
		_, err := a.Pool.Exec(ctx, `ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update`)
		require.NoError(t, err)
		_, err = a.Pool.Exec(ctx, `ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_truncate`)
		require.NoError(t, err)
		_, err = a.Pool.Exec(ctx, `DELETE FROM audit_log WHERE seq > 3`)
		require.NoError(t, err)
		v, err := a.VerifyAudit(ctx)
		require.NoError(t, err)
		require.False(t, v.OK, "the chain alone is still consistent; the anchor for entry 5 is missing")
		require.EqualValues(t, 5, *v.FirstBadSeq)
		require.Contains(t, v.Message, "anchored")
	})

	t.Run("the cutover in the file must match the configured one", func(t *testing.T) {
		b := New(a.Pool, config.Config{AuditHMACKey: cutKey, AuditAnchorFile: file, AuditKeyedFromSeq: 3}, a.Clock)
		v, err := b.VerifyAudit(ctx)
		require.NoError(t, err)
		require.False(t, v.OK)
		require.Contains(t, v.Message, "AUDIT_KEYED_FROM_SEQ")
	})
}
