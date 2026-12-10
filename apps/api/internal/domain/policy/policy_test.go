package policy_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/policy"
)

func TestNadia1_DefaultsAreFiveThousandAndTravelTwoThousand(t *testing.T) {
	c := policy.Defaults()
	require.EqualValues(t, 500_000, c.Threshold(false))
	require.EqualValues(t, 200_000, c.Threshold(true))
	require.EqualValues(t, 2_500_000, c.DelegateCapUSDMinor)
}

func TestNormalizeKeepsZeroSLAAndFillsGaps(t *testing.T) {
	c := policy.Config{COOThresholdUSDMinor: 700_000, TravelThresholdUSDMinor: 900_000, ReminderHours: 0, EscalationHours: 0}.Normalize()
	require.Equal(t, 0, c.ReminderHours, "zero hours is allowed so reminders can be tested without waiting")
	require.Equal(t, 0, c.EscalationHours)
	require.Equal(t, 30, c.SplitWindowDays)
	require.EqualValues(t, 700_000, c.HoldToConfirmUSDMinor, "press-and-hold defaults to the COO threshold")
	c = policy.Config{COOThresholdUSDMinor: 1, TravelThresholdUSDMinor: 1, ReminderHours: -3, EscalationHours: -1}.Normalize()
	require.Equal(t, 24, c.ReminderHours)
	require.Equal(t, 48, c.EscalationHours)
	require.EqualValues(t, 2_500_000, c.DelegateCapUSDMinor, "a version without a cap gets the default")
}

func TestValidate(t *testing.T) {
	require.Empty(t, policy.Defaults().Validate())
	require.Len(t, policy.Config{}.Validate(), 2)
	bad := policy.Defaults()
	bad.DelegateCapUSDMinor = -1
	require.Len(t, bad.Validate(), 1)
}
