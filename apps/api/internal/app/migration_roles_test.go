package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
)

// Migration 00403 creates the application role when it is missing and grants on audit_log INSERT and SELECT only, so the
// order "roles, then app start" no longer matters. Run here under another role name, which does not exist yet.
func TestRoleMigrationCreatesTheMissingRoleAndGrantsAppendOnly(t *testing.T) {
	w := newWorld(t)
	raw, err := os.ReadFile(filepath.Join(dbtest.MigrationsDir(), "00403_app_role_ensure.sql"))
	require.NoError(t, err)
	up := strings.SplitN(string(raw), "-- +goose Down", 2)[0]
	var sb strings.Builder
	for _, line := range strings.Split(up, "\n") {
		if !strings.HasPrefix(line, "-- +goose") {
			sb.WriteString(line + "\n")
		}
	}
	sql := strings.ReplaceAll(sb.String(), "preflight_app", "pf_app_00403")
	var exists bool
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='pf_app_00403')`).Scan(&exists))
	require.False(t, exists)

	_, err = w.pool.Exec(w.ctx, sql)
	require.NoError(t, err)
	_, err = w.pool.Exec(w.ctx, sql)
	require.NoError(t, err, "running it again is harmless")
	var login bool
	require.NoError(t, w.pool.QueryRow(w.ctx, `SELECT rolcanlogin FROM pg_roles WHERE rolname='pf_app_00403'`).Scan(&login))
	require.False(t, login, "created without a login; 10-roles.sh sets the password")
	_, err = w.pool.Exec(w.ctx, `ALTER ROLE pf_app_00403 LOGIN PASSWORD 'x'`)
	require.NoError(t, err)

	cc := w.pool.Config().ConnConfig.Copy()
	cc.User, cc.Password = "pf_app_00403", "x"
	pc := w.pool.Config().Copy()
	pc.ConnConfig = cc
	pool, err := pgxpool.NewWithConfig(w.ctx, pc)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	_, err = pool.Exec(w.ctx, `INSERT INTO audit_log (action, entity_type, prev_hash, hash, summary) VALUES ('t','t','p','h','s')`)
	require.NoError(t, err)
	var n int
	require.NoError(t, pool.QueryRow(w.ctx, `SELECT count(*) FROM audit_log`).Scan(&n))
	_, err = pool.Exec(w.ctx, `UPDATE audit_log SET summary='x'`)
	var pe *pgconn.PgError
	require.ErrorAs(t, err, &pe)
	require.Equal(t, "42501", pe.Code)
}
