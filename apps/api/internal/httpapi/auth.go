package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gofiber/fiber/v3"
	"golang.org/x/oauth2"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

type userKey struct{}

const (
	sessionCookie = "pf_session"
	oidcCookie    = "pf_oidc"
	sessionTTL    = 12 * time.Hour
)

// Authenticator resolves a person from a session cookie, an OIDC bearer token, or (tests, local dev) X-Dev-User.
type Authenticator struct {
	App *app.App
	Cfg config.Config
	Log *slog.Logger
	// One signing key per purpose, derived from SESSION_SECRET with distinct labels (HKDF): a token minted for one
	// purpose cannot verify for another, even if the formats were ever made to look alike.
	sessionKey []byte
	flowKey    []byte
	provider   *oidc.Provider
	// verifiers holds one verifier per accepted audience: the web client for the browser flow, plus the MCP client and the
	// MCP resource URL for bearer tokens. Each insists on its own audience, so a token issued to another application of the
	// same identity provider is refused.
	verifiers []*oidc.IDTokenVerifier
	oauth     *oauth2.Config
	client    *http.Client
}

const (
	typSession = "pf-session"
	typFlow    = "pf-oidc-flow"
)

func NewAuthenticator(ctx context.Context, a *app.App, cfg config.Config, log *slog.Logger) *Authenticator {
	au := &Authenticator{App: a, Cfg: cfg, Log: log, sessionKey: config.DeriveKey(cfg.SessionSecret, "session-cookie"), flowKey: config.DeriveKey(cfg.SessionSecret, "oidc-flow")}
	if cfg.OIDCIssuer != "" {
		au.client = &http.Client{Timeout: 10 * time.Second, Transport: rewriteTransport{from: cfg.OIDCIssuer, to: cfg.OIDCInternalURL, next: http.DefaultTransport}}
	}
	return au
}

// rewriteTransport sends back-channel calls (discovery, JWKS, token) to the internal Keycloak address
// while tokens keep the public issuer. Browsers only ever see the public URL.
type rewriteTransport struct {
	from, to string
	next     http.RoundTripper
}

func (t rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.to != "" && t.from != "" {
		f, e1 := url.Parse(t.from)
		o, e2 := url.Parse(t.to)
		if e1 == nil && e2 == nil && r.URL.Host == f.Host {
			r2 := r.Clone(r.Context())
			r2.URL.Scheme, r2.URL.Host = o.Scheme, o.Host
			r2.Host = o.Host
			return t.next.RoundTrip(r2)
		}
	}
	return t.next.RoundTrip(r)
}

// Init discovers the identity provider. It retries in the background so the API can start before Keycloak is up.
func (a *Authenticator) Init(ctx context.Context) error {
	if a.Cfg.OIDCIssuer == "" {
		return nil
	}
	cctx := oidc.ClientContext(ctx, a.client)
	p, err := oidc.NewProvider(cctx, a.Cfg.OIDCIssuer)
	if err != nil {
		return err
	}
	a.provider = p
	a.verifiers = nil
	for _, aud := range a.audiences() {
		a.verifiers = append(a.verifiers, p.Verifier(&oidc.Config{ClientID: aud}))
	}
	ep := p.Endpoint()
	a.oauth = &oauth2.Config{ClientID: a.Cfg.OIDCClientID, Endpoint: ep, RedirectURL: strings.TrimRight(a.Cfg.PublicURL, "/") + "/auth/callback", Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}
	return nil
}

// audiences are the token audiences this API accepts. The first is the web client (the id_token of the browser flow);
// the others are what a bearer access token for MCP and API clients may be issued to.
func (a *Authenticator) audiences() []string {
	out := []string{a.Cfg.OIDCClientID}
	for _, extra := range []string{a.Cfg.OIDCMCPClientID, a.Cfg.MCPResourceURL} {
		if extra != "" {
			out = append(out, extra)
		}
	}
	return out
}

func (a *Authenticator) Ready() bool { return a.Cfg.OIDCIssuer == "" || a.provider != nil }

// ----- session cookie -----

type sessionClaims struct {
	Typ string `json:"typ"`
	UID string `json:"u"`
	Exp int64  `json:"e"`
	IDT string `json:"t,omitempty"`
}

func sign(key, payload []byte) string {
	m := hmac.New(sha256.New, key)
	m.Write(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func unsign(key []byte, s string) ([]byte, bool) {
	i := strings.IndexByte(s, '.')
	if i < 0 {
		return nil, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(s[:i])
	if err != nil {
		return nil, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(s[i+1:])
	if err != nil {
		return nil, false
	}
	m := hmac.New(sha256.New, key)
	m.Write(payload)
	return payload, hmac.Equal(sig, m.Sum(nil))
}

func (a *Authenticator) setSession(c fiber.Ctx, userID, idToken string) {
	c.Cookie(&fiber.Cookie{Name: sessionCookie, Value: a.sessionValue(userID, idToken), Path: "/", HTTPOnly: true, Secure: strings.HasPrefix(a.Cfg.PublicURL, "https"), SameSite: "Lax", MaxAge: int(sessionTTL.Seconds())})
}

func (a *Authenticator) sessionValue(userID, idToken string) string {
	b, _ := json.Marshal(sessionClaims{Typ: typSession, UID: userID, Exp: time.Now().Add(sessionTTL).Unix(), IDT: idToken})
	return sign(a.sessionKey, b)
}

// parseSession checks signature, purpose and expiry of a session cookie value.
func (a *Authenticator) parseSession(raw string) (sessionClaims, bool) {
	payload, ok := unsign(a.sessionKey, raw)
	if !ok {
		return sessionClaims{}, false
	}
	var sc sessionClaims
	if json.Unmarshal(payload, &sc) != nil || sc.Typ != typSession || time.Now().Unix() > sc.Exp {
		return sessionClaims{}, false
	}
	return sc, true
}

func (a *Authenticator) clearSession(c fiber.Ctx) {
	c.Cookie(&fiber.Cookie{Name: sessionCookie, Value: "", Path: "/", HTTPOnly: true, MaxAge: -1, SameSite: "Lax"})
}

func (a *Authenticator) sessionUser(ctx context.Context, c fiber.Ctx) (app.User, sessionClaims, bool) {
	raw := c.Cookies(sessionCookie)
	if raw == "" {
		return app.User{}, sessionClaims{}, false
	}
	sc, ok := a.parseSession(raw)
	if !ok {
		return app.User{}, sessionClaims{}, false
	}
	u, err := a.App.UserByID(ctx, sc.UID)
	if err != nil || !u.Active {
		return app.User{}, sc, false
	}
	return u, sc, true
}

// Resolve identifies the caller. Inactive people are refused on every request, so a leaver loses access at once.
func (a *Authenticator) Resolve(c fiber.Ctx) (app.User, bool) {
	ctx := c.Context()
	if u, _, ok := a.sessionUser(ctx, c); ok {
		return u, true
	}
	if h := c.Get("Authorization"); strings.HasPrefix(h, "Bearer ") && len(a.verifiers) > 0 {
		if u, err := a.UserFromBearer(ctx, strings.TrimPrefix(h, "Bearer ")); err == nil {
			return u, true
		}
	}
	if a.Cfg.DevAuth {
		if h := c.Get("X-Dev-User"); h != "" {
			if u, err := a.App.UserByEmail(ctx, strings.TrimSpace(h)+"@orvane.example"); err == nil && u.Active {
				return u, true
			}
			if u, err := a.App.UserByEmail(ctx, strings.TrimSpace(h)); err == nil && u.Active {
				return u, true
			}
		}
	}
	return app.User{}, false
}

// UserFromBearer verifies an OIDC access token with the same verifier the browser flow uses (MCP, API clients).
func (a *Authenticator) UserFromBearer(ctx context.Context, token string) (app.User, error) {
	u, _, err := a.UserFromBearerExp(ctx, token)
	return u, err
}

func (a *Authenticator) UserFromBearerExp(ctx context.Context, token string) (app.User, time.Time, error) {
	if len(a.verifiers) == 0 {
		return app.User{}, time.Time{}, errors.New("sign-in is not configured")
	}
	cctx := oidc.ClientContext(ctx, a.client)
	var t *oidc.IDToken
	var err error
	for _, v := range a.verifiers {
		if t, err = v.Verify(cctx, token); err == nil {
			break
		}
	}
	if err != nil {
		return app.User{}, time.Time{}, err
	}
	u, err := a.userFor(ctx, t)
	if err != nil {
		return app.User{}, time.Time{}, err
	}
	return u, t.Expiry, nil
}

// identityClaims are the claims that name a person. The email must be one the identity provider says it verified.
type identityClaims struct {
	Email         string `json:"email"`
	EmailVerified any    `json:"email_verified"`
}

var errEmailUnverified = errors.New("the identity provider has not verified this email address")

// verifiedEmail returns the email to match a person on, or an error. A missing email_verified claim fails closed, except on
// the demo Keycloak (DEMO_MODE, realm "preflight"), whose realm sets it true for every user and may omit the claim in tokens.
func (a *Authenticator) verifiedEmail(c identityClaims) (string, error) {
	email := strings.ToLower(strings.TrimSpace(c.Email))
	if email == "" {
		return "", errors.New("the token carries no email address")
	}
	switch v := c.EmailVerified.(type) {
	case bool:
		if v {
			return email, nil
		}
	case string:
		if strings.EqualFold(v, "true") {
			return email, nil
		}
	case nil:
		if a.demoKeycloak() {
			return email, nil
		}
	}
	return "", errEmailUnverified
}

func (a *Authenticator) demoKeycloak() bool {
	return a.Cfg.DemoMode && strings.HasSuffix(strings.TrimRight(a.Cfg.OIDCIssuer, "/"), "/realms/preflight")
}

func (a *Authenticator) userFor(ctx context.Context, t *oidc.IDToken) (app.User, error) {
	var claims identityClaims
	if err := t.Claims(&claims); err != nil {
		return app.User{}, err
	}
	email, err := a.verifiedEmail(claims)
	if err != nil {
		return app.User{}, err
	}
	u, err := a.App.UserByEmail(ctx, email)
	if err != nil || !u.Active {
		return app.User{}, errors.New("no active person for this token")
	}
	return u, nil
}

// PortsAuth adapts Resolve for the platform lane.
func (a *Authenticator) PortsAuth() ports.Auth {
	return func(c fiber.Ctx) (ports.Actor, bool) {
		u, ok := a.Resolve(c)
		if !ok {
			return ports.Actor{}, false
		}
		return ports.Actor{ID: u.ID, Roles: u.Roles}, true
	}
}

// Require is the middleware for protected routes.
func (s *Server) require(c fiber.Ctx) error {
	u, ok := s.Auth.Resolve(c)
	if !ok {
		c.Set("WWW-Authenticate", `Bearer realm="preflight"`)
		return &app.Problem{Status: http.StatusUnauthorized, Code: "unauthenticated", Title: "Sign in to continue", Detail: "Your session has ended or you are not signed in."}
	}
	c.Locals(userKey{}, u)
	return c.Next()
}

func (s *Server) requireRole(roles ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		u := me(c)
		for _, r := range roles {
			if u.Has(r) {
				return c.Next()
			}
		}
		return app.Forbidden("This area is for " + strings.Join(roles, ", "))
	}
}

func me(c fiber.Ctx) app.User {
	u, _ := c.Locals(userKey{}).(app.User)
	return u
}

// ----- browser flow -----

type flowState struct {
	Typ      string `json:"typ"`
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Return   string `json:"r"`
	Exp      int64  `json:"e"`
}

func randToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func safeReturn(s string) string {
	if s == "" || !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") || strings.Contains(s, "\\") {
		return "/"
	}
	return s
}

func (s *Server) login(c fiber.Ctx) error {
	a := s.Auth
	if a.oauth == nil {
		if err := a.Init(c.Context()); err != nil || a.oauth == nil {
			return &app.Problem{Status: 503, Code: "sign_in_unavailable", Title: "Sign-in is not available yet", Detail: "The identity provider is not reachable. Try again in a moment."}
		}
	}
	st := flowState{Typ: typFlow, State: randToken(16), Nonce: randToken(16), Verifier: oauth2.GenerateVerifier(), Return: safeReturn(c.Query("return_to")), Exp: time.Now().Add(10 * time.Minute).Unix()}
	b, _ := json.Marshal(st)
	c.Cookie(&fiber.Cookie{Name: oidcCookie, Value: sign(a.flowKey, b), Path: "/auth", HTTPOnly: true, Secure: strings.HasPrefix(a.Cfg.PublicURL, "https"), SameSite: "Lax", MaxAge: 600})
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(st.Verifier), oidc.Nonce(st.Nonce)}
	if h := c.Query("login_hint"); h != "" {
		opts = append(opts, oauth2.SetAuthURLParam("login_hint", h))
	}
	return c.Redirect().Status(http.StatusFound).To(a.oauth.AuthCodeURL(st.State, opts...))
}

func (s *Server) callback(c fiber.Ctx) error {
	a := s.Auth
	payload, ok := unsign(a.flowKey, c.Cookies(oidcCookie))
	var st flowState
	if !ok || json.Unmarshal(payload, &st) != nil || st.Typ != typFlow || time.Now().Unix() > st.Exp || st.State == "" || st.State != c.Query("state") {
		return &app.Problem{Status: 400, Code: "bad_state", Title: "That sign-in link is not valid", Detail: "Start again from the sign-in page."}
	}
	c.Cookie(&fiber.Cookie{Name: oidcCookie, Value: "", Path: "/auth", MaxAge: -1})
	if e := c.Query("error"); e != "" {
		return c.Redirect().Status(http.StatusFound).To("/?signin_error=" + url.QueryEscape(e))
	}
	if a.oauth == nil {
		return &app.Problem{Status: 503, Code: "sign_in_unavailable", Title: "Sign-in is not available yet"}
	}
	ctx := oidc.ClientContext(c.Context(), a.client)
	tok, err := a.oauth.Exchange(ctx, c.Query("code"), oauth2.VerifierOption(st.Verifier))
	if err != nil {
		s.Log.Warn("code exchange failed", "err", err)
		return &app.Problem{Status: 400, Code: "code_exchange_failed", Title: "Sign-in could not be completed", Detail: "Start again from the sign-in page."}
	}
	raw, _ := tok.Extra("id_token").(string)
	if len(a.verifiers) == 0 {
		return &app.Problem{Status: 503, Code: "sign_in_unavailable", Title: "Sign-in is not available yet"}
	}
	idt, err := a.verifiers[0].Verify(ctx, raw) // audience: the web client
	if err != nil || idt.Nonce != st.Nonce {
		return &app.Problem{Status: 400, Code: "bad_id_token", Title: "Sign-in could not be verified"}
	}
	u, err := a.userFor(c.Context(), idt)
	if errors.Is(err, errEmailUnverified) {
		s.Log.Warn("sign-in refused: email not verified by the identity provider")
		return c.Redirect().Status(http.StatusFound).To("/?signin_error=email_not_verified")
	}
	if err != nil {
		return c.Redirect().Status(http.StatusFound).To("/?signin_error=no_access")
	}
	a.setSession(c, u.ID, raw)
	return c.Redirect().Status(http.StatusFound).To(st.Return)
}

func (s *Server) logout(c fiber.Ctx) error {
	a := s.Auth
	idt := ""
	if _, sc, ok := a.sessionUser(c.Context(), c); ok {
		idt = sc.IDT
	}
	a.clearSession(c)
	end := strings.TrimRight(a.Cfg.PublicURL, "/") + "/"
	if a.Cfg.OIDCIssuer != "" {
		q := url.Values{"post_logout_redirect_uri": {end}, "client_id": {a.Cfg.OIDCClientID}}
		if idt != "" {
			q.Set("id_token_hint", idt)
		}
		end = strings.TrimRight(a.Cfg.OIDCIssuer, "/") + "/protocol/openid-connect/logout?" + q.Encode()
	}
	return c.JSON(fiber.Map{"end_session_url": end})
}
