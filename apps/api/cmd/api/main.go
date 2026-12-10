package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/moeidsaleem/preflight/apps/api/db"
	"github.com/moeidsaleem/preflight/apps/api/internal/ai"
	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/httpapi"
	"github.com/moeidsaleem/preflight/apps/api/internal/mcp"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/jobs"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
	"github.com/moeidsaleem/preflight/apps/api/internal/seed"
	"github.com/moeidsaleem/preflight/apps/api/internal/webdist"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	cfg := config.Load()
	fatal, warn := cfg.Check()
	for _, w := range warn {
		log.Warn("INSECURE CONFIGURATION: " + w)
	}
	if len(fatal) > 0 {
		for _, f := range fatal {
			log.Error("refusing to start", "reason", f)
		}
		os.Exit(1)
	}
	cfg.FillAuditKey()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	migrateURL := cfg.MigrateDatabaseURL
	if migrateURL == "" {
		migrateURL = cfg.DatabaseURL
	}
	if err := migrate(ctx, migrateURL); err != nil {
		log.Error("migrate", "err", err)
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		log.Info("migrations applied")
		return
	}
	pcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Error("database url", "err", err)
		os.Exit(1)
	}
	pcfg.MaxConns = 24 // a request in an idempotency transaction holds one; River, the relay and the bus need their own
	pcfg.ConnConfig.RuntimeParams["application_name"] = "preflight-api"
	pcfg.ConnConfig.Tracer = otelpgx.NewTracer() // database spans join the trace of the request that caused them
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if len(os.Args) > 1 && os.Args[1] == "seed" { // preflight seed [--force]
		res, err := seed.Run(ctx, pool, cfg, seed.Options{Force: len(os.Args) > 2 && os.Args[2] == "--force", History: true}, log)
		if err != nil {
			log.Error("seed", "err", err)
			os.Exit(1)
		}
		log.Info("seed finished", "skipped", res.Skipped, "people", res.People, "requests", res.Requests, "chain_ok", res.Verified)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "audit-verify" { // preflight audit-verify: exit 1 when the audit chain does not verify
		v, err := app.New(pool, cfg, nil).VerifyAudit(ctx)
		if err != nil {
			log.Error("audit verify", "err", err)
			os.Exit(2)
		}
		_ = json.NewEncoder(os.Stdout).Encode(v)
		if !v.OK {
			os.Exit(1)
		}
		return
	}
	// Rules that changed since the database was written are applied once, through the audit chain, before anything serves.
	if err := app.New(pool, cfg, nil).ApplyUpgrades(ctx); err != nil {
		log.Error("upgrade", "err", err)
		os.Exit(1)
	}
	if cfg.SeedOnStart {
		if res, err := seed.Run(ctx, pool, cfg, seed.Options{History: true}, log); err != nil {
			log.Error("seed on start", "err", err)
			os.Exit(1)
		} else if !res.Skipped {
			log.Info("seeded Orvane Group", "people", res.People, "requests", res.Requests)
		}
	}

	// Trace IDs exist even with no exporter, so every response carries a traceparent.
	// With an OTLP endpoint the platform lane installs the exporting providers instead.
	if cfg.OTLPEndpoint == "" {
		tp := sdktrace.NewTracerProvider()
		otel.SetTracerProvider(tp)
		defer func() { _ = tp.Shutdown(context.Background()) }()
	}

	core := app.New(pool, cfg, nil)
	core.AI = ai.NewServiceFromEnv(os.Getenv, cfg.DemoMode, log)
	if m, err := telemetry.NewMetrics(); err != nil {
		log.Warn("AI cap metrics unavailable", "err", err)
	} else {
		core.Metrics = m
	}
	perUser, global := cfg.AIReadCaps()
	log.Info("AI read caps per UTC day", "per_user", perUser, "global", global)
	bus := "postgres"
	if cfg.NatsURL != "" {
		bus = "nats"
	}
	srv := &httpapi.Server{App: core, Cfg: cfg, Pool: pool, Log: log, Auth: httpapi.NewAuthenticator(ctx, core, cfg, log),
		Build: httpapi.BuildInfo{Version: cfg.Version, Commit: cfg.Commit, BuiltAt: cfg.BuiltAt, AI: core.AI.Enabled(), AIMode: core.AI.Mode(), Bus: bus}.WithDemo(cfg.DemoMode)}

	// the identity provider may start after us: keep trying in the background
	go func() {
		for ctx.Err() == nil {
			if err := srv.Auth.Init(ctx); err == nil {
				log.Info("identity provider ready", "issuer", cfg.OIDCIssuer)
				return
			} else {
				log.Warn("identity provider not ready", "err", err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
			}
		}
	}()

	f := fiber.New(fiber.Config{AppName: "preflight", ErrorHandler: srv.ErrorHandler, BodyLimit: 12 << 20, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second})
	f.Use(httpapi.SecurityHeaders)
	f.Use(compress.New(compress.Config{Next: func(c fiber.Ctx) bool { return c.Path() == "/api/v1/events/stream" }}))
	api := srv.Routes(f)
	plat, err := platform.Start(ctx, platform.Deps{Pool: pool, Clock: core.Clock, Log: log, API: api, Root: f, Auth: srv.Auth.PortsAuth(), Admin: srv.AdminOnly(), Audit: srv.PlatformAudit(),
		Config: platform.Config{NatsURL: cfg.NatsURL, PublicURL: cfg.PublicURL, SMTPAddr: cfg.SMTPAddr, TeamsWebhookURL: cfg.TeamsWebhookURL, SCIMToken: cfg.SCIMToken,
			OTLPEndpoint: cfg.OTLPEndpoint, ServiceVersion: cfg.Version, DemoMode: cfg.DemoMode, SetupTelemetry: cfg.OTLPEndpoint != ""}})
	if err != nil {
		log.Error("platform", "err", err)
		os.Exit(1)
	}
	defer plat.Stop(context.Background())
	srv.Ready = plat.Ready
	srv.Build.Bus = plat.Mode
	mcpURL := cfg.MCPResourceURL
	if mcpURL == "" {
		mcpURL = strings.TrimRight(cfg.PublicURL, "/") + "/mcp"
	}
	mb := &httpapi.MCPBackend{S: srv}
	mcp.Mount(f, mcp.New(mcp.Config{Backend: mb, Authenticator: mb, Signer: mcp.NewSigner(config.DeriveKey(cfg.SessionSecret, "mcp-confirm")), Logger: log, Version: cfg.Version, ResourceURL: mcpURL, Issuer: cfg.OIDCIssuer}))
	srv.Extras(ctx, f)
	srv.WatchAuditChain(ctx, 15*time.Minute)
	httpapi.MountDocs(f, os.Getenv("DOCS_DIR"))
	httpapi.MountSPA(f, webdist.Dist())

	go func() {
		<-ctx.Done()
		_ = f.ShutdownWithTimeout(10 * time.Second)
	}()
	log.Info("listening", "addr", cfg.Addr, "version", cfg.Version, "ai", core.AI.Mode(), "bus", bus)
	if err := f.Listen(cfg.Addr, fiber.ListenConfig{DisableStartupMessage: true}); err != nil {
		log.Error("listen", "err", err)
		os.Exit(1)
	}
}

// migrate runs as the owner credential (MIGRATE_DATABASE_URL), which the running app never holds: schema changes,
// River's tables and the grants to the application role all happen here.
func migrate(ctx context.Context, dsn string) error {
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()
	goose.SetBaseFS(db.Migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	if err := goose.Up(sqlDB, "migrations"); err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	return jobs.Migrate(ctx, pool)
}
