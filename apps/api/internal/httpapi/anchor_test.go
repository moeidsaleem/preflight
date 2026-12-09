package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

func TestAuditAnchorIsPublishedOncePerDayAndOnlyForAVerifiedChain(t *testing.T) {
	var logs bytes.Buffer
	s := &Server{Log: slog.New(slog.NewJSONHandler(&logs, nil))}
	lastAnchor.Store(nil)
	t.Cleanup(func() { lastAnchor.Store(nil) })
	t0 := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	ok := app.Verification{OK: true, Checked: 42, HeadSeq: 42, HeadHash: "abc123", ChainVersion: 2}

	require.False(t, s.anchorIfDue(app.Verification{OK: false, HeadSeq: 42, HeadHash: "bad"}, t0), "a chain that does not verify is never anchored")
	require.False(t, s.anchorIfDue(app.Verification{OK: true}, t0), "an empty log has nothing to anchor")
	require.Nil(t, lastAnchor.Load())

	require.True(t, s.anchorIfDue(ok, t0))
	var line map[string]any
	require.NoError(t, json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &line))
	require.Equal(t, "audit anchor", line["msg"])
	require.EqualValues(t, 42, line["seq"])
	require.Equal(t, "abc123", line["head_hash"])
	require.Equal(t, int64(42), lastAnchor.Load().Seq)

	ok2 := ok
	ok2.HeadSeq, ok2.HeadHash = 50, "def456"
	require.False(t, s.anchorIfDue(ok2, t0.Add(23*time.Hour)), "the 15-minute checks do not re-anchor within the day")
	require.Equal(t, "abc123", lastAnchor.Load().Hash)
	require.True(t, s.anchorIfDue(ok2, t0.Add(24*time.Hour)))
	require.Equal(t, "def456", lastAnchor.Load().Hash)
}
