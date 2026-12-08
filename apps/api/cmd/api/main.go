package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/moeidsaleem/preflight/apps/api/internal/config"
	"github.com/moeidsaleem/preflight/apps/api/internal/server"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	app := fiber.New(fiber.Config{AppName: "preflight"})
	bus := "postgres"
	if cfg.NatsURL != "" {
		bus = "nats"
	}
	server.RegisterHealth(app, pool, server.BuildInfo{Version: cfg.Version, Commit: cfg.Commit, BuiltAt: cfg.BuiltAt, AI: cfg.AnthropicKey != "", Bus: bus})

	go func() {
		<-ctx.Done()
		_ = app.Shutdown()
	}()
	slog.Info("listening", "addr", cfg.Addr)
	if err := app.Listen(cfg.Addr, fiber.ListenConfig{DisableStartupMessage: true}); err != nil {
		slog.Error("listen", "err", err)
		os.Exit(1)
	}
}
