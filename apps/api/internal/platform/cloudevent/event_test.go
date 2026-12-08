package cloudevent_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

func TestSubjectsAndEnvelope(t *testing.T) {
	require.Equal(t, "request.step_approved", cloudevent.TypeTail(cloudevent.StepApproved))
	require.Equal(t, "preflight.request.step_approved.0194-abc", cloudevent.NATSSubject(cloudevent.StepApproved, "0194-abc"))
	require.Equal(t, "preflight.request.step_approved.>", cloudevent.NATSFilter(cloudevent.StepApproved))
	require.Equal(t, "preflight.directory.user_deprovisioned.a_b", cloudevent.NATSSubject(cloudevent.UserDeprovisioned, "a.b"), "dots in a key never add subject tokens")
	require.Equal(t, "step_approved", cloudevent.ShortName(cloudevent.StepApproved))

	ev, err := cloudevent.New(cloudevent.RequestSubmitted, "req-1", map[string]any{"request_id": "req-1"}, "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01", time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Equal(t, "1.0", ev.SpecVersion)
	b, err := ev.Marshal()
	require.NoError(t, err)
	back, err := cloudevent.Unmarshal(b)
	require.NoError(t, err)
	require.Equal(t, ev.ID, back.ID)
	require.Equal(t, ev.Traceparent, back.Traceparent)
	var d struct {
		RequestID string `json:"request_id"`
	}
	require.NoError(t, back.Decode(&d))
	require.Equal(t, "req-1", d.RequestID)

	_, err = cloudevent.Unmarshal([]byte(`{"id":"not-a-uuid","type":"x","subject":"y"}`))
	require.Error(t, err)
	_, err = cloudevent.Unmarshal([]byte(`{"type":"x","subject":"y"}`))
	require.Error(t, err)
}

func TestEndedEventsAreRequestEvents(t *testing.T) {
	for _, typ := range []string{cloudevent.RequestWithdrawn, cloudevent.RequestCancelled, cloudevent.RequestClosed} {
		require.Contains(t, cloudevent.RequestEventTypes, typ)
		require.Contains(t, cloudevent.AllTypes, typ)
	}
	require.Equal(t, "com.orvane.preflight.request.withdrawn.v1", cloudevent.RequestWithdrawn)
}
