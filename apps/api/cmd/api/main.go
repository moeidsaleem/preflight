package main

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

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
	"github.com/moeidsaleem/preflight/apps/api/internal/webdist"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := migrate(cfg.DatabaseURL); err != nil {
		log.Error("migrate", "err", err)
		os.Exit(1)
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Trace IDs exist even with no exporter, so every response carries a traceparent.
	tp := sdktrace.NewTracerProvider()
	otel.SetTracerProvider(tp)
	defer func() { _ = tp.Shutdown(context.Background()) }()

	core := app.New(pool, cfg, nil)
	core.AI = ai.NewServiceFromEnv(os.Getenv, cfg.DemoMode, log)
	bus := "postgres"
	if cfg.NatsURL != "" {
		bus = "nats"
	}
	srv := &httpapi.Server{App: core, Cfg: cfg, Pool: pool, Log: log, Auth: httpapi.NewAuthenticator(ctx, core, cfg, log),
		Build: httpapi.BuildInfo{Version: cfg.Version, Commit: cfg.Commit, BuiltAt: cfg.BuiltAt, AI: core.AI.Enabled(), AIMode: core.AI.Mode(), Bus: bus}}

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
	f.Use(compress.New())
	srv.Routes(f)
	srv.Extras(ctx, f)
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

func migrate(dsn string) error {
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	goose.SetBaseFS(db.Migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(sqlDB, "migrations")
}
