package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
)

const testKey = "0123456789abcdef0123456789abcdef-audit-key"

func (w *world) withKey(key string, keyedFrom ...int64) *app.App {
	cfg := config.Config{AuditHMACKey: key}
	if len(keyedFrom) > 0 {
		cfg.AuditKeyedFromSeq = keyedFrom[0]
	}
	return app.New(w.pool, cfg, w.clk)
}

func (w *world) disableAuditTrigger() {
	w.t.Helper()
	_, err := w.pool.Exec(w.ctx, `ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update`)
	require.NoError(w.t, err)
}

// Rows written before the key existed stay on the unkeyed chain; new rows are keyed; the whole chain verifies, and the
// key matters from the first keyed row onwards.
func TestAuditChainIsKeyedAndLegacyRowsStillVerify(t *testing.T) {
	w := newWorld(t)
	w.approvedAt("lucas.mbeki", "PRO", 900) // written with no key: chain_version 1
	var legacy int64
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT count(*) FROM audit_log WHERE chain_version = 1`).Scan(&legacy))
	require.Positive(t, legacy)

	keyed := w.withKey(testKey, legacy+1) // the cutover, as the upgrade records it outside the database
	w.app = keyed
	w.approvedAt("lucas.mbeki", "PRO", 800)

	var v2 int64
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT count(*) FROM audit_log WHERE chain_version = 2`).Scan(&v2))
	require.Positive(t, v2)

	v, err := keyed.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
	require.EqualValues(t, legacy+v2, v.Checked)
	require.Equal(t, 2, v.ChainVersion)
	require.Equal(t, legacy+v2, v.HeadSeq)

	// without the key the keyed rows cannot be checked, and the chain says so rather than passing
	nokey, err := w.withKey("").VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.False(t, nokey.OK)
	require.EqualValues(t, legacy+1, *nokey.FirstBadSeq)

	// a different key fails at the first keyed row
	wrong, err := w.withKey("another-key-another-key-another-key", legacy+1).VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.False(t, wrong.OK)
	require.EqualValues(t, legacy+1, *wrong.FirstBadSeq)
}

// Someone with the owner login can switch the trigger off and edit a keyed row. They cannot make the hash agree again
// without the key, so verification fails at exactly that row.
func TestKeyedRowCannotBeForgedWithoutTheKey(t *testing.T) {
	w := newWorld(t)
	w.app = w.withKey(testKey)
	w.approvedAt("lucas.mbeki", "PRO", 900)
	v, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)

	w.disableAuditTrigger()
	_, err = w.pool.Exec(w.ctx, `UPDATE audit_log SET summary = 'nothing happened' WHERE seq = 2`)
	require.NoError(t, err)
	v, err = w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.False(t, v.OK)
	require.EqualValues(t, 2, *v.FirstBadSeq)
}

// Once keyed rows exist an unkeyed row may not follow them: that would be a way back to the forgeable chain.
func TestChainCannotGoBackToTheUnkeyedVersion(t *testing.T) {
	w := newWorld(t)
	w.app = w.withKey(testKey)
	w.approvedAt("lucas.mbeki", "PRO", 900)
	w.app = w.withKey("") // an app started without the key writes unkeyed rows
	w.approvedAt("lucas.mbeki", "PRO", 700)
	// even with a (wrong, far too late) cutover the step back after a keyed row is refused
	v, err := w.withKey(testKey, 1000).VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.False(t, v.OK)
	require.Contains(t, v.Message, "older chain version")
	v, err = w.withKey(testKey).VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.False(t, v.OK)
	require.Contains(t, v.Message, "must be keyed")
}

// The running application's login may INSERT and SELECT on audit_log and nothing else, whatever the trigger says.
func TestAppRoleCanOnlyAppendToTheAuditLog(t *testing.T) {
	w := newWorld(t)
	_, err := w.pool.Exec(w.ctx, `
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'preflight_app') THEN CREATE ROLE preflight_app LOGIN PASSWORD 'app-test-pw'; END IF;
END $$`)
	require.NoError(t, err)
	_, err = w.pool.Exec(w.ctx, `ALTER ROLE preflight_app LOGIN PASSWORD 'app-test-pw'`)
	require.NoError(t, err)
	_, err = w.pool.Exec(w.ctx, `GRANT CONNECT ON DATABASE `+pgx.Identifier{w.pool.Config().ConnConfig.Database}.Sanitize()+` TO preflight_app`)
	require.NoError(t, err)

	// the grants are the real migration, run as the owner (the role did not exist when the template was built)
	raw, err := os.ReadFile(filepath.Join(dbtest.MigrationsDir(), "00401_app_role_grants.sql"))
	require.NoError(t, err)
	up := strings.SplitN(string(raw), "-- +goose Down", 2)[0]
	var sb strings.Builder
	for _, line := range strings.Split(up, "\n") {
		if !strings.HasPrefix(line, "-- +goose") {
			sb.WriteString(line + "\n")
		}
	}
	_, err = w.pool.Exec(w.ctx, sb.String())
	require.NoError(t, err)
	// a table the owner creates later is covered by the default privileges
	_, err = w.pool.Exec(w.ctx, `CREATE TABLE zz_created_later (x int)`)
	require.NoError(t, err)

	cc := w.pool.Config().ConnConfig.Copy()
	cc.User, cc.Password = "preflight_app", "app-test-pw"
	pc := w.pool.Config().Copy()
	pc.ConnConfig = cc
	rolePool, err := pgxpool.NewWithConfig(w.ctx, pc)
	require.NoError(t, err)
	t.Cleanup(rolePool.Close)

	// the application itself keeps working as that role
	w.app = app.New(rolePool, config.Config{AuditHMACKey: testKey}, w.clk)
	w.approvedAt("lucas.mbeki", "PRO", 900)
	v, err := w.app.VerifyAudit(w.ctx)
	require.NoError(t, err)
	require.True(t, v.OK, v.Message)
	_, err = rolePool.Exec(w.ctx, `INSERT INTO zz_created_later VALUES (1)`)
	require.NoError(t, err)
	_, err = rolePool.Exec(w.ctx, `UPDATE users SET display_name = display_name`)
	require.NoError(t, err)

	for _, stmt := range []string{
		`UPDATE audit_log SET summary = 'x' WHERE seq = 1`,
		`DELETE FROM audit_log WHERE seq = 1`,
		`TRUNCATE audit_log`,
		`ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update`,
		`DROP TABLE audit_log`,
	} {
		_, err := rolePool.Exec(w.ctx, stmt)
		var pe *pgconn.PgError
		require.ErrorAs(t, err, &pe, stmt)
		require.Equal(t, "42501", pe.Code, "%s: %s", stmt, pe.Message) // insufficient_privilege, before any trigger is consulted
	}
}
