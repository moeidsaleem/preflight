// Package httpapi is the HTTP surface of packages/contract/openapi.yaml. Handlers hold no rules: they parse, call
// internal/app and render. Idempotency, auth, problem+json and tracing are middleware.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
)

type Server struct {
	App   *app.App
	Cfg   config.Config
	Pool  *pgxpool.Pool
	Log   *slog.Logger
	Auth  *Authenticator
	Ready func(ctx context.Context) error
	Build BuildInfo
	// Mounts add routes owned by other lanes (platform, mcp).
	Mounts  []func(ctx context.Context, f *fiber.App)
	metrics *httpMetrics
}

type BuildInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	BuiltAt string `json:"built_at"`
	AI      bool   `json:"ai_enabled"`
	AIMode  string `json:"ai_mode,omitempty"`
	Bus     string `json:"bus"`
	// Only present when DEMO_MODE is on, so a reviewer can see which environment they are in.
	Environment string `json:"environment,omitempty"`
	DemoMode    bool   `json:"demo_mode,omitempty"`
}

// WithDemo marks the build as the reviewer demo environment when DEMO_MODE is on; otherwise it is returned unchanged.
func (b BuildInfo) WithDemo(demo bool) BuildInfo {
	if demo {
		b.Environment, b.DemoMode = "Reviewer demo environment", true
	}
	return b
}

type problemBody struct {
	Type    string           `json:"type"`
	Title   string           `json:"title"`
	Status  int              `json:"status"`
	Detail  string           `json:"detail,omitempty"`
	TraceID string           `json:"trace_id,omitempty"`
	Errors  []app.FieldError `json:"errors,omitempty"`
	// Daily cap refusals (429): which cap, its size, and when it resets.
	Scope      string `json:"scope,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	RetryAfter int    `json:"retry_after_seconds,omitempty"`
	ResetsAt   string `json:"resets_at,omitempty"`
}

// ErrorHandler renders every error as RFC 9457 problem+json.
func (s *Server) ErrorHandler(c fiber.Ctx, err error) error {
	status, code, title, detail := 500, "internal", "Something went wrong on our side", ""
	var fields []app.FieldError
	var p *app.Problem
	var fe *fiber.Error
	var capBody problemBody
	switch {
	case errors.As(err, &p):
		status, code, title, detail, fields = p.Status, p.Code, p.Title, p.Detail, p.Fields
		if p.RetryAfter > 0 {
			c.Set(fiber.HeaderRetryAfter, strconv.Itoa(p.RetryAfter))
			capBody = problemBody{Scope: p.Scope, Limit: p.Limit, RetryAfter: p.RetryAfter, ResetsAt: p.ResetsAt}
		}
	case errors.As(err, &fe):
		status, title, detail = fe.Code, http.StatusText(fe.Code), fe.Message
		code = strings.ReplaceAll(strings.ToLower(http.StatusText(fe.Code)), " ", "_")
	default:
		s.Log.Error("unhandled error", "err", err, "route", redactPath(c.Path()), "trace_id", traceIDOf(c))
	}
	if status >= 500 && p == nil {
		detail = "Try again in a moment. If it keeps happening, tell the administrator."
	}
	capBody.Type, capBody.Title, capBody.Status, capBody.Detail, capBody.TraceID, capBody.Errors = code, title, status, detail, traceIDOf(c), fields
	return c.Status(status).JSON(capBody, "application/problem+json")
}

func traceIDOf(c fiber.Ctx) string {
	if sc := trace.SpanContextFromContext(c.Context()); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return ""
}

var tcProp = propagation.TraceContext{}

// tracing starts a server span per request, joins an incoming traceparent, and echoes the trace back.
func (s *Server) tracing(c fiber.Ctx) error {
	hdr := propagation.MapCarrier{"traceparent": c.Get("traceparent"), "tracestate": c.Get("tracestate")}
	ctx := tcProp.Extract(c.Context(), hdr)
	ctx, span := otel.Tracer("preflight/http").Start(ctx, c.Method()+" "+routeLabel(c), trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()
	c.SetContext(ctx)
	if sc := span.SpanContext(); sc.IsValid() {
		out := propagation.MapCarrier{}
		tcProp.Inject(ctx, out)
		c.Set("traceparent", out.Get("traceparent"))
	}
	start := time.Now()
	err := c.Next()
	status := c.Response().StatusCode()
	if err != nil {
		var p *app.Problem
		var fe *fiber.Error
		switch {
		case errors.As(err, &p):
			status = p.Status
		case errors.As(err, &fe):
			status = fe.Code
		default:
			status = 500
		}
	}
	route := routeLabel(c)
	s.recordRequest(ctx, c.Method(), route, status, time.Since(start))
	span.SetAttributes(attribute.String("http.route", route), attribute.Int("http.status_code", status), attribute.String("http.method", c.Method()))
	if status >= 500 {
		span.SetStatus(codes.Error, http.StatusText(status))
	}
	attrs := []any{"method", c.Method(), "route", route, "status", status, "latency_ms", time.Since(start).Milliseconds(), "request_id", c.Get("X-Request-Id")}
	if sc := span.SpanContext(); sc.IsValid() {
		attrs = append(attrs, "trace_id", sc.TraceID().String(), "span_id", sc.SpanID().String())
	}
	if u, ok := c.Locals(userKey{}).(app.User); ok {
		attrs = append(attrs, "actor_id", u.ID)
	}
	if !strings.HasPrefix(route, "/livez") && !strings.HasPrefix(route, "/readyz") && !strings.HasPrefix(route, "/assets") {
		s.Log.Info("request", attrs...)
	}
	return err
}

func routeLabel(c fiber.Ctx) string {
	if r := c.Route(); r != nil && r.Path != "" {
		return r.Path
	}
	return redactPath(c.Path())
}

// redactPath hides the secret that follows /action-links/, /action/ and /approve/ in a path (the single-use token of an
// emailed link), so it never reaches a log line, a trace attribute or the stored idempotency route.
func redactPath(p string) string {
	segs := strings.Split(p, "/")
	for i := 0; i < len(segs)-1; i++ {
		switch segs[i] {
		case "action-links", "action", "approve":
			for j := i + 1; j < len(segs); j++ {
				if segs[j] != "" {
					segs[j] = "[redacted]"
				}
			}
			return strings.Join(segs, "/")
		}
	}
	return p
}

func (s *Server) requestID(c fiber.Ctx) error {
	id := c.Get("X-Request-Id")
	if id == "" || len(id) > 64 {
		id = uuidString()
	}
	c.Request().Header.Set("X-Request-Id", id)
	c.Set("X-Request-Id", id)
	return c.Next()
}
