// Package config reads every environment variable the API uses (see deploy/.env.example).
package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr            string
	DatabaseURL     string
	NatsURL         string
	PublicURL       string
	OIDCIssuer      string
	OIDCInternalURL string
	OIDCClientID    string
	SessionSecret   string
	SMTPAddr        string
	SCIMToken       string
	DemoMode        bool
	StorageDir      string
	AnthropicKey    string
	AIModel         string
	OTLPEndpoint    string
	TeamsWebhookURL string
	MCPResourceURL  string
	DevAuth         bool // tests and local dev only: trust X-Dev-User
	SeedOnStart     bool // seed Orvane Group on start when the directory is empty
	Version         string
	Commit          string
	BuiltAt         string
}

func Load() Config {
	return Config{
		Addr:            env("ADDR", ":8080"),
		DatabaseURL:     env("DATABASE_URL", "postgres://preflight:preflight@localhost:5432/preflight?sslmode=disable"),
		NatsURL:         os.Getenv("NATS_URL"),
		PublicURL:       env("PUBLIC_URL", "http://localhost:8080"),
		OIDCIssuer:      os.Getenv("OIDC_ISSUER"),
		OIDCInternalURL: os.Getenv("OIDC_INTERNAL_URL"),
		OIDCClientID:    env("OIDC_CLIENT_ID", "preflight-web"),
		SessionSecret:   env("SESSION_SECRET", "dev-only-change-me-dev-only-change-me"),
		SMTPAddr:        env("SMTP_ADDR", "localhost:1025"),
		SCIMToken:       os.Getenv("SCIM_TOKEN"),
		DemoMode:        boolEnv("DEMO_MODE", false),
		StorageDir:      env("STORAGE_DIR", "./data/uploads"),
		AnthropicKey:    os.Getenv("ANTHROPIC_API_KEY"),
		AIModel:         env("AI_MODEL", "claude-sonnet-5-5"),
		OTLPEndpoint:    os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		TeamsWebhookURL: os.Getenv("TEAMS_WEBHOOK_URL"),
		MCPResourceURL:  os.Getenv("MCP_RESOURCE_URL"),
		DevAuth:         boolEnv("DEV_AUTH", false),
		SeedOnStart:     boolEnv("SEED_ON_START", false),
		Version:         env("APP_VERSION", "dev"),
		Commit:          env("APP_COMMIT", "none"),
		BuiltAt:         env("APP_BUILT_AT", "unknown"),
	}
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func boolEnv(k string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
