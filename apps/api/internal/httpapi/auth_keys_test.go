package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/mcp"
)

func testAuth(secret string) *Authenticator {
	return NewAuthenticator(context.Background(), nil, config.Config{SessionSecret: secret}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

const secret = "test-secret-test-secret-test-secret"

// A confirmation token minted for MCP must never work as a session cookie, nor the reverse: the keys are derived per
// purpose and every token also names its purpose.
func TestTokensOfOnePurposeNeverWorkForAnother(t *testing.T) {
	a := testAuth(secret)
	signer := mcp.NewSigner(config.DeriveKey(secret, "mcp-confirm"))
	confirm, _, _ := signer.Issue("00000000-0000-0000-0000-000000000001", "req-1", "approve", 3, "rev", "")

	_, ok := a.parseSession(confirm)
	require.False(t, ok, "an MCP confirm token is not a session cookie")
	_, _, _, err := signer.Verify(a.sessionValue("00000000-0000-0000-0000-000000000001", ""), "00000000-0000-0000-0000-000000000001", "req-1", "approve", "")
	require.ErrorIs(t, err, mcp.ErrBadToken, "a session cookie is not a confirm token")

	// the unseparated design: one key (the raw secret) signs both. A confirm token under that key must still not pass,
	// because the session parser insists on its own key and on typ.
	legacy := mcp.NewSigner([]byte(secret))
	old, _, _ := legacy.Issue("00000000-0000-0000-0000-000000000001", "req-1", "approve", 3, "rev", "")
	_, ok = a.parseSession(old)
	require.False(t, ok)

	// same key, wrong purpose: a payload signed with the session key that names another typ is refused
	for _, typ := range []string{"", "mcp-confirm", typFlow} {
		b, _ := json.Marshal(sessionClaims{Typ: typ, UID: "x", Exp: time.Now().Add(time.Hour).Unix()})
		_, ok = a.parseSession(sign(a.sessionKey, b))
		require.False(t, ok, "typ %q", typ)
	}
	// and the sign-in flow cookie is not a session either
	b, _ := json.Marshal(flowState{Typ: typFlow, Exp: time.Now().Add(time.Hour).Unix()})
	_, ok = a.parseSession(sign(a.flowKey, b))
	require.False(t, ok)

	sc, ok := a.parseSession(a.sessionValue("u-1", "idt"))
	require.True(t, ok)
	require.Equal(t, "u-1", sc.UID)
	require.Equal(t, typSession, sc.Typ)

	other := testAuth("another-secret-another-secret-12345")
	_, ok = other.parseSession(a.sessionValue("u-1", ""))
	require.False(t, ok, "a different secret derives different keys")
}

func TestExpiredSessionIsRefused(t *testing.T) {
	a := testAuth(secret)
	b, _ := json.Marshal(sessionClaims{Typ: typSession, UID: "u", Exp: time.Now().Add(-time.Minute).Unix()})
	_, ok := a.parseSession(sign(a.sessionKey, b))
	require.False(t, ok)
}

func TestRedactPathHidesEmailedLinkTokens(t *testing.T) {
	for in, want := range map[string]string{
		"/api/v1/action-links/s3cr3tTOKEN": "/api/v1/action-links/[redacted]",
		"/action/s3cr3tTOKEN":              "/action/[redacted]",
		"/approve/s3cr3tTOKEN":             "/approve/[redacted]",
		"/api/v1/requests/123":             "/api/v1/requests/123",
		"/api/v1/approvals/abc/approve":    "/api/v1/approvals/abc/approve",
		"/action/s3cr3tTOKEN/extra":        "/action/[redacted]/[redacted]",
		"/":                                "/",
	} {
		require.Equal(t, want, redactPath(in), in)
	}
}

func TestVerifiedEmailRules(t *testing.T) {
	strict := &Authenticator{Cfg: config.Config{OIDCIssuer: "https://login.example/realms/other"}}
	demo := &Authenticator{Cfg: config.Config{DemoMode: true, OIDCIssuer: "https://auth.preflight.example/realms/preflight"}}
	demoOtherIssuer := &Authenticator{Cfg: config.Config{DemoMode: true, OIDCIssuer: "https://login.microsoftonline.com/tenant/v2.0"}}
	for _, tc := range []struct {
		name string
		a    *Authenticator
		c    identityClaims
		ok   bool
	}{
		{"verified", strict, identityClaims{Email: "A@B.example", EmailVerified: true}, true},
		{"verified as string", strict, identityClaims{Email: "a@b.example", EmailVerified: "true"}, true},
		{"not verified", strict, identityClaims{Email: "a@b.example", EmailVerified: false}, false},
		{"absent, strict", strict, identityClaims{Email: "a@b.example"}, false},
		{"absent, demo keycloak", demo, identityClaims{Email: "a@b.example"}, true},
		{"absent, demo mode but another issuer", demoOtherIssuer, identityClaims{Email: "a@b.example"}, false},
		{"false, demo keycloak", demo, identityClaims{Email: "a@b.example", EmailVerified: false}, false},
		{"no email", strict, identityClaims{EmailVerified: true}, false},
	} {
		email, err := tc.a.verifiedEmail(tc.c)
		require.Equal(t, tc.ok, err == nil, tc.name)
		if tc.ok {
			require.Equal(t, "a@b.example", email, "emails are compared in lower case")
		}
	}
}
