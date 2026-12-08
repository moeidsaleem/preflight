package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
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
	App      *app.App
	Cfg      config.Config
	Log      *slog.Logger
	secret   []byte
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth    *oauth2.Config
	client   *http.Client
}

func NewAuthenticator(ctx context.Context, a *app.App, cfg config.Config, log *slog.Logger) *Authenticator {
	au := &Authenticator{App: a, Cfg: cfg, Log: log, secret: []byte(cfg.SessionSecret)}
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
	a.verifier = p.Verifier(&oidc.Config{SkipClientIDCheck: true})
	ep := p.Endpoint()
	a.oauth = &oauth2.Config{ClientID: a.Cfg.OIDCClientID, Endpoint: ep, RedirectURL: strings.TrimRight(a.Cfg.PublicURL, "/") + "/auth/callback", Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}
	return nil
}

func (a *Authenticator) Ready() bool { return a.Cfg.OIDCIssuer == "" || a.provider != nil }

// ----- session cookie -----

type sessionClaims struct {
	UID string `json:"u"`
	Exp int64  `json:"e"`
	IDT string `json:"t,omitempty"`
}

func (a *Authenticator) sign(payload []byte) string {
	m := hmac.New(sha256.New, a.secret)
	m.Write(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *Authenticator) unsign(s string) ([]byte, bool) {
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
	m := hmac.New(sha256.New, a.secret)
	m.Write(payload)
	return payload, hmac.Equal(sig, m.Sum(nil))
}

func (a *Authenticator) setSession(c fiber.Ctx, userID, idToken string) {
	b, _ := json.Marshal(sessionClaims{UID: userID, Exp: time.Now().Add(sessionTTL).Unix(), IDT: idToken})
	c.Cookie(&fiber.Cookie{Name: sessionCookie, Value: a.sign(b), Path: "/", HTTPOnly: true, Secure: strings.HasPrefix(a.Cfg.PublicURL, "https"), SameSite: "Lax", MaxAge: int(sessionTTL.Seconds())})
}

func (a *Authenticator) clearSession(c fiber.Ctx) {
	c.Cookie(&fiber.Cookie{Name: sessionCookie, Value: "", Path: "/", HTTPOnly: true, MaxAge: -1, SameSite: "Lax"})
}

func (a *Authenticator) sessionUser(ctx context.Context, c fiber.Ctx) (app.User, sessionClaims, bool) {
	raw := c.Cookies(sessionCookie)
	if raw == "" {
		return app.User{}, sessionClaims{}, false
	}
	payload, ok := a.unsign(raw)
	if !ok {
		return app.User{}, sessionClaims{}, false
	}
	var sc sessionClaims
	if json.Unmarshal(payload, &sc) != nil || time.Now().Unix() > sc.Exp {
		return app.User{}, sc, false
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
	if h := c.Get("Authorization"); strings.HasPrefix(h, "Bearer ") && a.verifier != nil {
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
	if a.verifier == nil {
		return app.User{}, time.Time{}, errors.New("sign-in is not configured")
	}
	cctx := oidc.ClientContext(ctx, a.client)
	t, err := a.verifier.Verify(cctx, token)
	if err != nil {
		return app.User{}, time.Time{}, err
	}
	var claims struct {
		Email string `json:"email"`
		Name  string `json:"preferred_username"`
	}
	if err := t.Claims(&claims); err != nil {
		return app.User{}, time.Time{}, err
	}
	email := claims.Email
	if email == "" && claims.Name != "" {
		email = claims.Name + "@orvane.example"
	}
	u, err := a.App.UserByEmail(ctx, email)
	if err != nil || !u.Active {
		return app.User{}, time.Time{}, errors.New("no active person for this token")
	}
	return u, t.Expiry, nil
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
	st := flowState{State: randToken(16), Nonce: randToken(16), Verifier: oauth2.GenerateVerifier(), Return: safeReturn(c.Query("return_to")), Exp: time.Now().Add(10 * time.Minute).Unix()}
	b, _ := json.Marshal(st)
	c.Cookie(&fiber.Cookie{Name: oidcCookie, Value: a.sign(b), Path: "/auth", HTTPOnly: true, Secure: strings.HasPrefix(a.Cfg.PublicURL, "https"), SameSite: "Lax", MaxAge: 600})
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(st.Verifier), oidc.Nonce(st.Nonce)}
	if h := c.Query("login_hint"); h != "" {
		opts = append(opts, oauth2.SetAuthURLParam("login_hint", h))
	}
	return c.Redirect().Status(http.StatusFound).To(a.oauth.AuthCodeURL(st.State, opts...))
}

func (s *Server) callback(c fiber.Ctx) error {
	a := s.Auth
	payload, ok := a.unsign(c.Cookies(oidcCookie))
	var st flowState
	if !ok || json.Unmarshal(payload, &st) != nil || time.Now().Unix() > st.Exp || st.State == "" || st.State != c.Query("state") {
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
	idt, err := a.verifier.Verify(ctx, raw)
	if err != nil || idt.Nonce != st.Nonce {
		return &app.Problem{Status: 400, Code: "bad_id_token", Title: "Sign-in could not be verified"}
	}
	var claims struct {
		Email string `json:"email"`
		Name  string `json:"preferred_username"`
	}
	_ = idt.Claims(&claims)
	email := claims.Email
	if email == "" && claims.Name != "" {
		email = claims.Name + "@orvane.example"
	}
	u, err := a.App.UserByEmail(c.Context(), email)
	if err != nil || !u.Active {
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
	if c.Method() == fiber.MethodGet {
		return c.Redirect().Status(http.StatusFound).To(end)
	}
	return c.JSON(fiber.Map{"end_session_url": end})
}

var _ = fmt.Sprintf
