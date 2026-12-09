package httpapi_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/ai"
)

func (e *env) extractWithKey(user, key string, data []byte) resp {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.SetBoundary("preflight-test-boundary") // a retry sends the same bytes, so the idempotency hash matches
	fw, _ := w.CreateFormFile("file", "q.pdf")
	_, _ = fw.Write(data)
	_ = w.Close()
	req := httptest.NewRequest("POST", "/api/v1/extract", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Dev-User", user)
	req.Header.Set("Idempotency-Key", key)
	res, err := e.f.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	require.NoError(e.t, err)
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(res.Body)
	e.checkContract(req, res, raw)
	return resp{Status: res.StatusCode, Header: res.Header, Raw: raw}
}

func pdf() []byte { return []byte("%PDF-1.4\n% " + uuid.NewString() + "\n") }

func TestExtractOverTheDailyCapIs429WithRetryAfter(t *testing.T) {
	e := newEnv(t)
	e.app.AI = ai.NewService(ai.NewMock(), nil, nil)
	e.app.Cfg.AIReadsPerUserPerDay = 2
	for i := 0; i < 2; i++ {
		require.Equal(t, 200, e.extractWithKey("lucas.mbeki", uuid.NewString(), pdf()).Status)
	}
	r := e.extractWithKey("lucas.mbeki", uuid.NewString(), pdf())
	require.Equal(t, 429, r.Status, string(r.Raw))
	require.Equal(t, "54000", r.Header.Get("Retry-After"), "09:00 UTC to midnight")
	require.Equal(t, "application/problem+json", r.Header.Get("Content-Type"))
	b := r.JSON(t)
	require.Equal(t, "ai_read_cap_user", b["type"])
	require.Equal(t, "user", b["scope"])
	require.EqualValues(t, 2, b["limit"])
	require.EqualValues(t, 54000, b["retry_after_seconds"])
	require.Equal(t, "2026-12-09T00:00:00Z", b["resets_at"])
	require.NotEmpty(t, b["detail"])
}

func TestExtractRetriedWithTheSameKeyIsReplayedAndCountedOnce(t *testing.T) {
	e := newEnv(t)
	e.app.AI = ai.NewService(ai.NewMock(), nil, nil)
	e.app.Cfg.AIReadsPerUserPerDay = 1
	key, data := uuid.NewString(), pdf()
	first := e.extractWithKey("lucas.mbeki", key, data)
	require.Equal(t, 200, first.Status)
	again := e.extractWithKey("lucas.mbeki", key, data)
	require.Equal(t, 200, again.Status, "a retry at the cap is a replay, not a second read")
	require.Equal(t, "true", again.Header.Get("Idempotent-Replay"))
	require.Equal(t, 429, e.extractWithKey("lucas.mbeki", uuid.NewString(), pdf()).Status)
}

func TestACappedKeyCanBeRetriedTomorrow(t *testing.T) {
	e := newEnv(t)
	e.app.AI = ai.NewService(ai.NewMock(), nil, nil)
	e.app.Cfg.AIReadsPerUserPerDay = 1
	require.Equal(t, 200, e.extractWithKey("lucas.mbeki", uuid.NewString(), pdf()).Status)
	key, data := uuid.NewString(), pdf()
	require.Equal(t, 429, e.extractWithKey("lucas.mbeki", key, data).Status)
	e.clk.Advance(16 * time.Hour)
	require.Equal(t, 200, e.extractWithKey("lucas.mbeki", key, data).Status, "the refusal left no key behind")
}
