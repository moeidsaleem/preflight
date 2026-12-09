// Package platform is the lane that runs the asynchronous half of Preflight: outbox relay, event bus
// (NATS JetStream or Postgres-only), notifier, River jobs, projections, SSE, SCIM and telemetry.
// The API process calls Start once.
package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bizmetrics"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/deadletter"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/jobs"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/notify"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/offboard"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/outbox"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/projections"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/scim"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/sse"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/visibility"
)

// Config is the environment-derived part of Deps.
type Config struct {
	NatsURL         string // empty: Postgres-only bus
	PublicURL       string
	SMTPAddr        string
	SMTPUser        string
	SMTPPassword    string
	EmailFrom       string
	TeamsWebhookURL string
	SCIMToken       string
	OTLPEndpoint    string // http://preflight-lgtm:4318 ; also read from OTEL_EXPORTER_OTLP_ENDPOINT by the caller
	ServiceVersion  string
	DemoMode        bool
	// SetupTelemetry installs the OTLP trace and metric providers. Leave false if the process already did (telemetry.Setup).
	SetupTelemetry bool
	// ConfirmPath is the web route that opens the confirm screen for an emailed link (token appended). Default /action.
	ConfirmPath string
	// EscalationOverdueAfter is what the "overdue approvals" gauge counts from (default 48h).
	EscalationOverdueAfter time.Duration
}

// Deps is everything the platform needs from the API process.
type Deps struct {
	Pool   *pgxpool.Pool
	Config Config
	Clock  clock.Clock
	Log    *slog.Logger

	// API is the router mounted at /api/v1; Root is the app root (SCIM lives at /scim/v2).
	API  fiber.Router
	Root fiber.Router
	// Auth resolves the caller; Admin is middleware enforcing the admin role.
	Auth  ports.Auth
	Admin fiber.Handler

	Audit    ports.Auditor        // core's hash-chained audit writer (nil: platform actions are not audited)
	Sessions ports.SessionRevoker // nil: core's auth already rejects inactive users on every request
	Tokens   notify.TokenIssuer   // nil: default writes action_tokens (sha256 hex of the raw token)
	Mailer   notify.Mailer        // nil: SMTP at Config.SMTPAddr
	Teams    notify.TeamsPoster   // nil: HTTP POST
}

// Platform exposes what the rest of the API process needs.
type Platform struct {
	Bus        bus.Bus
	Notifier   *notify.Notifier
	Receipts   *notify.Receipts
	Hub        *sse.Hub
	Jobs       *jobs.Suite
	Dead       *deadletter.Service
	Metrics    *telemetry.Metrics
	Visibility *visibility.Checker
	SCIM       *scim.Server
	Mode       string // "nats" or "postgres"

	cancel   context.CancelFunc
	pool     *pgxpool.Pool
	shutdown func(context.Context) error
	done     chan struct{}
}

// Start migrates River, builds and starts the bus, relay, consumers and jobs, and mounts the HTTP routes.
func Start(ctx context.Context, d Deps) (*Platform, error) {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Clock == nil {
		d.Clock = clock.Real{}
	}
	if d.Config.EscalationOverdueAfter == 0 {
		d.Config.EscalationOverdueAfter = 48 * time.Hour
	}
	ctx, cancel := context.WithCancel(ctx)
	p := &Platform{cancel: cancel, pool: d.Pool, done: make(chan struct{})}
	fail := func(err error) (*Platform, error) {
		cancel()
		if p.Bus != nil {
			p.Bus.Close()
		}
		return nil, err
	}

	if d.Config.SetupTelemetry {
		sd, err := telemetry.Setup(ctx, telemetry.SetupConfig{Endpoint: d.Config.OTLPEndpoint, ServiceVersion: d.Config.ServiceVersion})
		if err != nil {
			d.Log.Warn("telemetry setup failed, continuing without export", "err", err.Error())
		} else {
			p.shutdown = sd
		}
	}
	m, err := telemetry.NewMetrics()
	if err != nil {
		return fail(err)
	}
	p.Metrics = m
	if err := telemetry.RegisterDBGauges(d.Pool, d.Config.EscalationOverdueAfter); err != nil {
		return fail(err)
	}
	if err := jobs.Migrate(ctx, d.Pool); err != nil {
		return fail(fmt.Errorf("river migrate: %w", err))
	}

	// bus
	dl := deadletter.NewStore(d.Pool)
	bopt := bus.Options{Logger: d.Log, Metrics: m, Seen: bus.PGSeen{Pool: d.Pool}, DeadLetters: dl}
	if d.Config.NatsURL != "" {
		nb, err := bus.NewNATS(d.Config.NatsURL, bopt)
		if err != nil {
			d.Log.Error("nats unavailable, falling back to the Postgres-only bus", "err", err.Error())
			p.Bus, p.Mode = bus.NewInline(bopt), "postgres"
		} else {
			p.Bus, p.Mode = nb, "nats"
		}
	} else {
		p.Bus, p.Mode = bus.NewInline(bopt), "postgres"
	}
	p.Visibility = &visibility.Checker{Pool: d.Pool}
	p.Dead = &deadletter.Service{Store: dl, Bus: p.Bus, Audit: d.Audit, Auth: d.Auth, Vis: p.Visibility}
	p.Receipts = &notify.Receipts{Pool: d.Pool}

	// notifier
	mailer := d.Mailer
	if mailer == nil {
		mailer = notify.SMTPMailer{Addr: d.Config.SMTPAddr, Username: d.Config.SMTPUser, Password: d.Config.SMTPPassword}
	}
	from := d.Config.EmailFrom
	if from == "" {
		from = "Preflight <preflight@orvane.example>"
	}
	p.Hub = sse.NewHub(p.Visibility, d.Auth)
	p.Notifier = notify.New(notify.Notifier{Pool: d.Pool, Mailer: mailer, Teams: d.Teams, Tokens: d.Tokens, Clock: d.Clock, Metrics: m, Log: d.Log,
		Cfg: notify.Config{PublicURL: d.Config.PublicURL, ActionPath: d.Config.ConfirmPath, EnvTeamsURL: d.Config.TeamsWebhookURL, DefaultFrom: from},
		OnCreated: func(user, id string) {
			p.Hub.ToUser(user, "notification.created", map[string]string{"notification_id": id})
		}})

	// jobs
	ev := outbox.Writer{Clock: d.Clock}
	p.Jobs = &jobs.Suite{Pool: d.Pool, Clock: d.Clock, Log: d.Log, Notifier: p.Notifier,
		Escalator:  &jobs.Escalator{Pool: d.Pool, Clock: d.Clock, Events: ev, Audit: d.Audit, Metrics: m, Log: d.Log},
		Renewer:    &jobs.Renewer{Pool: d.Pool, Clock: d.Clock, Events: ev, Audit: d.Audit, Log: d.Log},
		Delegation: &jobs.DelegationExpiry{Pool: d.Pool, Clock: d.Clock, Events: ev, Audit: d.Audit},
		Cleanup:    &jobs.Cleanup{Pool: d.Pool, Clock: d.Clock}}

	// consumers
	p.Bus.Register(bus.Consumer{Name: "notifier", Types: notify.EventTypes, Handle: p.Notifier.Handle})
	p.Bus.Register(projections.BusConsumer(d.Pool))
	p.Bus.Register(p.Jobs.Consumer())
	p.Bus.Register(p.Hub.Consumer())
	p.Bus.Register(bizmetrics.Consumer(d.Pool, m))
	if err := p.Bus.Start(ctx); err != nil {
		return fail(fmt.Errorf("bus: %w", err))
	}
	if err := p.Jobs.Start(ctx); err != nil {
		return fail(fmt.Errorf("jobs: %w", err))
	}

	// relay
	relay := &outbox.Relay{Pool: d.Pool, Pub: p.Bus, Clock: d.Clock, Log: d.Log}
	go func() {
		defer close(p.done)
		relay.Run(ctx)
	}()

	// scim
	p.SCIM = &scim.Server{Pool: d.Pool, Token: d.Config.SCIMToken, BaseURL: d.Config.PublicURL + "/scim/v2", Clock: d.Clock, Events: ev, Audit: d.Audit,
		Offboard: &offboard.Offboarder{Pool: d.Pool, Clock: d.Clock, Events: ev, Audit: d.Audit, Sessions: d.Sessions}, Log: d.Log}

	// routes
	if d.API != nil {
		p.Dead.Routes(d.API, d.Admin)
		(&notify.HTTP{N: p.Notifier, Receipts: p.Receipts, Vis: p.Visibility, Auth: d.Auth, Admin: d.Admin, Audit: d.Audit}).Routes(d.API)
		projections.Routes(d.API, d.Pool, d.Admin)
		p.Hub.Routes(d.API)
		p.SCIM.StatusRoute(d.API, d.Admin)
		p.Jobs.Routes(d.API, d.Admin, d.Config.DemoMode)
	}
	if d.Root != nil {
		p.SCIM.Routes(d.Root)
	}
	d.Log.Info("platform started", "bus", p.Mode, "scim", d.Config.SCIMToken != "")
	return p, nil
}

// Ready reports whether the bus is reachable and the outbox is not stuck (for /readyz).
func (p *Platform) Ready(ctx context.Context) error {
	if err := p.Bus.Ping(ctx); err != nil {
		return fmt.Errorf("bus: %w", err)
	}
	depth, age, err := outbox.Health(ctx, p.pool)
	if err != nil {
		return fmt.Errorf("outbox: %w", err)
	}
	if depth > 0 && age > 300 {
		return errors.New("outbox is not draining (oldest unpublished event is over 5 minutes old)")
	}
	return nil
}

// Stop shuts the platform down: relay, consumers, jobs, telemetry.
func (p *Platform) Stop(ctx context.Context) {
	p.cancel()
	select {
	case <-p.done:
	case <-ctx.Done():
	}
	_ = p.Jobs.Stop(ctx)
	p.Bus.Close()
	if p.shutdown != nil {
		_ = p.shutdown(ctx)
	}
}
