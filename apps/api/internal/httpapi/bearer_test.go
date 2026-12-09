package httpapi_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"

	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/httpapi"
)

// idp is a small OpenID provider: discovery, keys, and tokens signed with them.
type idp struct {
	srv    *httptest.Server
	signer jose.Signer
}

func newIDP(t *testing.T) *idp {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	jwk := jose.JSONWebKey{Key: key.Public(), KeyID: "k1", Algorithm: "RS256", Use: "sig"}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k1"}}, (&jose.SignerOptions{}).WithType("JWT"))
	require.NoError(t, err)
	p := &idp{signer: signer}
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/preflight/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		base := p.srv.URL + "/realms/preflight"
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": base, "jwks_uri": base + "/jwks", "authorization_endpoint": base + "/auth", "token_endpoint": base + "/token",
			"id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/realms/preflight/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{jwk}})
	})
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

func (p *idp) issuer() string { return p.srv.URL + "/realms/preflight" }

func (p *idp) token(t *testing.T, aud any, extra map[string]any) string {
	t.Helper()
	claims := map[string]any{"iss": p.issuer(), "sub": "user-1", "aud": aud, "iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix()}
	for k, v := range extra {
		if v == nil {
			delete(claims, k)
		} else {
			claims[k] = v
		}
	}
	s, err := jwt.Signed(p.signer).Claims(claims).Serialize()
	require.NoError(t, err)
	return s
}

func bearerAuth(t *testing.T, p *idp, e *env, mod func(*config.Config)) *httpapi.Authenticator {
	t.Helper()
	cfg := config.Config{OIDCIssuer: p.issuer(), OIDCClientID: "preflight-web", OIDCMCPClientID: "preflight-mcp", SessionSecret: "test-secret-test-secret-test-secret", PublicURL: "http://localhost:8080"}
	if mod != nil {
		mod(&cfg)
	}
	a := httpapi.NewAuthenticator(context.Background(), e.app, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, a.Init(context.Background()))
	return a
}

func TestBearerTokenMustBeIssuedForThisAPI(t *testing.T) {
	e := newEnv(t)
	p := newIDP(t)
	a := bearerAuth(t, p, e, nil)
	ctx := context.Background()
	good := map[string]any{"email": "lucas.mbeki@orvane.example", "email_verified": true}

	u, err := a.UserFromBearer(ctx, p.token(t, "preflight-mcp", good))
	require.NoError(t, err)
	require.Equal(t, "lucas.mbeki@orvane.example", u.Email)
	_, err = a.UserFromBearer(ctx, p.token(t, []string{"account", "preflight-mcp"}, good))
	require.NoError(t, err, "an extra audience does no harm")
	_, err = a.UserFromBearer(ctx, p.token(t, "preflight-web", good))
	require.NoError(t, err)

	for name, aud := range map[string]any{"another application of the same provider": "some-other-app", "the account audience only": "account", "no audience": nil} {
		_, err = a.UserFromBearer(ctx, p.token(t, aud, good))
		require.Error(t, err, name)
	}
	_, err = a.UserFromBearer(ctx, p.token(t, "preflight-mcp", map[string]any{"email": "lucas.mbeki@orvane.example", "email_verified": true, "exp": time.Now().Add(-time.Hour).Unix()}))
	require.Error(t, err, "expired")
}

func TestBearerTokenNeedsAVerifiedEmail(t *testing.T) {
	e := newEnv(t)
	p := newIDP(t)
	ctx := context.Background()
	strict := bearerAuth(t, p, e, func(c *config.Config) { c.DemoMode = false })
	email := "lucas.mbeki@orvane.example"

	_, err := strict.UserFromBearer(ctx, p.token(t, "preflight-mcp", map[string]any{"email": email, "email_verified": false}))
	require.Error(t, err, "the provider says the address is not verified")
	_, err = strict.UserFromBearer(ctx, p.token(t, "preflight-mcp", map[string]any{"email": email}))
	require.Error(t, err, "no email_verified claim fails closed")
	_, err = strict.UserFromBearer(ctx, p.token(t, "preflight-mcp", map[string]any{"email": email, "email_verified": "true"}))
	require.NoError(t, err, "some providers send the claim as a string")
	_, err = strict.UserFromBearer(ctx, p.token(t, "preflight-mcp", map[string]any{"preferred_username": "lucas.mbeki", "email_verified": true}))
	require.Error(t, err, "a person is never guessed from a username")
	_, err = strict.UserFromBearer(ctx, p.token(t, "preflight-mcp", map[string]any{"email": "nobody@orvane.example", "email_verified": true}))
	require.Error(t, err, "unknown person")

	// the demo Keycloak realm sets the flag for every user; a token that omits it is accepted there and only there
	demo := bearerAuth(t, p, e, func(c *config.Config) { c.DemoMode = true })
	_, err = demo.UserFromBearer(ctx, p.token(t, "preflight-mcp", map[string]any{"email": email}))
	require.NoError(t, err)
	_, err = demo.UserFromBearer(ctx, p.token(t, "preflight-mcp", map[string]any{"email": email, "email_verified": false}))
	require.Error(t, err, "an explicit false is never accepted")
}

func TestLogoutIsPostOnly(t *testing.T) {
	e := newEnv(t)
	for _, base := range []string{"/auth/logout", "/api/v1/auth/logout"} {
		// raw request: the refusal is deliberately not part of the contract
		res, err := e.f.Test(httptest.NewRequest("GET", base, nil), fiber.TestConfig{Timeout: 20 * time.Second})
		require.NoError(t, err)
		_ = res.Body.Close()
		require.Contains(t, []int{401, 404, 405}, res.StatusCode, "a GET (a link, an image) cannot sign anyone out: %s", base)
		require.Empty(t, res.Header.Get("Set-Cookie"), "and it does not touch the cookie")
		r := e.do("lucas.mbeki", "POST", base, map[string]any{}, nil)
		require.Equal(t, 200, r.Status, string(r.Raw))
		require.Contains(t, string(r.Raw), "end_session_url")
		require.Contains(t, r.Header.Get("Set-Cookie"), "pf_session=")
	}
}
