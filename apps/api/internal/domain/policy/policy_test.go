package policy_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/policy"
)

func TestVersionOneIsTheDraftFromTheCall(t *testing.T) {
	c := policy.V1()
	require.EqualValues(t, 500_000, c.Threshold(false), "Tom: I think it's 5000, don't quote me")
	require.EqualValues(t, 1_000_000, c.Threshold(true), "it's different for travel")
	require.Equal(t, 10, c.RevisionTolerancePct)
}

func TestNormalizeKeepsZeroSLAAndFillsGaps(t *testing.T) {
	c := policy.Config{COOThresholdUSDMinor: 700_000, TravelThresholdUSDMinor: 900_000, ReminderHours: 0, EscalationHours: 0}.Normalize()
	require.Equal(t, 0, c.ReminderHours, "zero hours is allowed so reminders can be tested without waiting")
	require.Equal(t, 0, c.EscalationHours)
	require.Equal(t, 30, c.SplitWindowDays)
	require.EqualValues(t, 700_000, c.HoldToConfirmUSDMinor, "press-and-hold defaults to the COO threshold")
	c = policy.Config{COOThresholdUSDMinor: 1, TravelThresholdUSDMinor: 1, ReminderHours: -3, EscalationHours: -1, RevisionTolerancePct: -5}.Normalize()
	require.Equal(t, 24, c.ReminderHours)
	require.Equal(t, 48, c.EscalationHours)
	require.Equal(t, 0, c.RevisionTolerancePct)
}

func TestValidate(t *testing.T) {
	require.Empty(t, policy.V1().Validate())
	require.Len(t, policy.Config{}.Validate(), 2)
	bad := policy.V1()
	bad.RevisionTolerancePct = 101
	require.Len(t, bad.Validate(), 1)
}
