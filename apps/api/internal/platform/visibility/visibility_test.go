package visibility_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/dbtest"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/testkit"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/visibility"
)

func TestMain(m *testing.M) {
	c := m.Run()
	dbtest.Terminate()
	os.Exit(c)
}

func TestRules(t *testing.T) {
	pool := dbtest.Pool(t)
	org := testkit.SeedOrg(t, pool)
	v := &visibility.Checker{Pool: pool}
	open := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 1000, "USD", 1, false)
	testkit.AddStep(t, pool, open, 1, "line_manager", org.Mia, "approved", time.Now())
	testkit.AddStep(t, pool, open, 2, "it", org.Daniel, "pending", time.Now())
	sens := testkit.NewRequest(t, pool, org, org.Leila, org.CatIT, "in_review", 1000, "USD", 1, true)
	testkit.AddStep(t, pool, sens, 1, "it", org.Daniel, "pending", time.Now())

	can := func(user string, r testkit.Req) bool {
		ok, err := v.CanSee(context.Background(), user, r.ID)
		require.NoError(t, err)
		return ok
	}
	// ordinary request
	for name, u := range map[string]string{"requester": org.Leila, "manager": org.Mia, "manager's manager": org.Priya, "COO": org.Nadia, "finance": org.Tom, "finance analyst": org.Sofia,
		"admin": org.Karim, "approver": org.Daniel, "department head": org.Priya} {
		require.True(t, can(u, open), name)
	}
	require.False(t, can(org.Omar, open), "unrelated manager")
	// sensitive: requester, approver, finance, COO only
	require.True(t, can(org.Leila, sens))
	require.True(t, can(org.Daniel, sens), "approver")
	require.True(t, can(org.Tom, sens), "finance")
	require.True(t, can(org.Nadia, sens), "COO")
	require.False(t, can(org.Karim, sens), "admin")
	require.False(t, can(org.Mia, sens), "line manager who is not an approver")
	require.False(t, can(org.Priya, sens))
	require.False(t, can(org.Omar, sens))
	// unknown ids are simply "no"
	ok, err := v.CanSee(context.Background(), org.Leila, "00000000-0000-0000-0000-000000000000")
	require.NoError(t, err)
	require.False(t, ok)
	// inactive users see nothing
	testkit.Exec(t, pool, `UPDATE users SET active=false WHERE id=$1`, org.Leila)
	require.False(t, can(org.Leila, open))
	// an active delegate sees what the delegator sees as approver
	testkit.Exec(t, pool, `INSERT INTO delegations (delegator_id, delegate_id, starts_at, ends_at, created_by) VALUES ($1,$2, now()-interval '1 day', now()+interval '1 day', $1)`, org.Daniel, org.Omar)
	require.True(t, can(org.Omar, open), "delegate of an approver")
	require.False(t, can(org.Omar, sens), "cover opens a restricted request only through the API, where the read is recorded")
}
