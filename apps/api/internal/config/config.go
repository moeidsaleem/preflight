// Package config reads every environment variable the API uses (see deploy/.env.example).
package config

import (
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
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
	OIDCMCPClientID string // second accepted audience for bearer tokens (the MCP client)
	SessionSecret   string
	AuditHMACKey    string // keys the audit hash chain (AUDIT_HMAC_KEY)
	// AuditKeyedFromSeq is the first audit sequence number written with the keyed chain (AUDIT_KEYED_FROM_SEQ). It is
	// recorded outside the database: every row from it on must be keyed, so the chain cannot be rewritten as unkeyed.
	// 0 means: take it from the anchor file, else 1 (a fresh install keyed from the first row).
	AuditKeyedFromSeq int64
	// AuditAnchorFile is an append-only file on a volume outside the database where each daily anchor is also written
	// (AUDIT_ANCHOR_FILE). Verification compares the chain against it. Empty disables it.
	AuditAnchorFile    string
	MigrateDatabaseURL string // owner credential for migrations; empty = DatabaseURL
	SMTPAddr           string
	SCIMToken          string
	DemoMode           bool
	StorageDir         string
	AnthropicKey       string
	AIModel            string
	// AIReadsPerUserPerDay and AIReadsGlobalPerDay cap AI reads of quotes and invoices per UTC day (AI_READS_PER_USER_PER_DAY,
	// AI_READS_GLOBAL_PER_DAY). Zero or unset means the default: 20 per person, 200 in all.
	AIReadsPerUserPerDay int
	AIReadsGlobalPerDay  int
	OTLPEndpoint         string
	TeamsWebhookURL      string
	MCPResourceURL       string
	DevAuth              bool // tests and local dev only: trust X-Dev-User
	SeedOnStart          bool // seed Orvane Group on start when the directory is empty
	Version              string
	Commit               string
	BuiltAt              string
}

func Load() Config {
	return Config{
		Addr:                 env("ADDR", ":8080"),
		DatabaseURL:          env("DATABASE_URL", "postgres://preflight:preflight@localhost:5432/preflight?sslmode=disable"),
		NatsURL:              os.Getenv("NATS_URL"),
		PublicURL:            env("PUBLIC_URL", "http://localhost:8080"),
		OIDCIssuer:           os.Getenv("OIDC_ISSUER"),
		OIDCInternalURL:      os.Getenv("OIDC_INTERNAL_URL"),
		OIDCClientID:         env("OIDC_CLIENT_ID", "preflight-web"),
		OIDCMCPClientID:      env("OIDC_MCP_CLIENT_ID", "preflight-mcp"),
		SessionSecret:        env("SESSION_SECRET", DefaultSessionSecret),
		AuditHMACKey:         strings.TrimSpace(os.Getenv("AUDIT_HMAC_KEY")),
		AuditKeyedFromSeq:    int64Env("AUDIT_KEYED_FROM_SEQ"),
		AuditAnchorFile:      strings.TrimSpace(os.Getenv("AUDIT_ANCHOR_FILE")),
		MigrateDatabaseURL:   strings.TrimSpace(os.Getenv("MIGRATE_DATABASE_URL")),
		SMTPAddr:             env("SMTP_ADDR", "localhost:1025"),
		SCIMToken:            os.Getenv("SCIM_TOKEN"),
		DemoMode:             boolEnv("DEMO_MODE", false),
		StorageDir:           env("STORAGE_DIR", "./data/uploads"),
		AnthropicKey:         os.Getenv("ANTHROPIC_API_KEY"),
		AIModel:              env("AI_MODEL", "claude-sonnet-5-5"),
		AIReadsPerUserPerDay: int(int64Env("AI_READS_PER_USER_PER_DAY")),
		AIReadsGlobalPerDay:  int(int64Env("AI_READS_GLOBAL_PER_DAY")),
		OTLPEndpoint:         os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		TeamsWebhookURL:      os.Getenv("TEAMS_WEBHOOK_URL"),
		MCPResourceURL:       os.Getenv("MCP_RESOURCE_URL"),
		DevAuth:              boolEnv("DEV_AUTH", false),
		SeedOnStart:          boolEnv("SEED_ON_START", false),
		Version:              env("APP_VERSION", "dev"),
		Commit:               env("APP_COMMIT", "none"),
		BuiltAt:              env("APP_BUILT_AT", "unknown"),
	}
}

// DefaultSessionSecret is the public placeholder used when SESSION_SECRET is unset. It is not a secret.
const DefaultSessionSecret = "dev-only-change-me-dev-only-change-me"

// Check returns what must stop the process from starting, and what deserves a loud warning.
// Outside DEMO_MODE and DEV_AUTH, the default session secret and a missing AUDIT_HMAC_KEY are fatal.
func (c Config) Check() (fatal []string, warn []string) {
	weak := c.DemoMode || c.DevAuth
	if c.SessionSecret == DefaultSessionSecret {
		if weak {
			warn = append(warn, "SESSION_SECRET is the public default: anyone can forge sessions. Fine on a laptop, never on a shared host.")
		} else {
			fatal = append(fatal, "SESSION_SECRET is the public default; set a real secret (openssl rand -hex 32)")
		}
	}
	if len(c.SessionSecret) < 32 && c.SessionSecret != DefaultSessionSecret {
		if weak {
			warn = append(warn, "SESSION_SECRET is shorter than 32 characters")
		} else {
			fatal = append(fatal, "SESSION_SECRET must be at least 32 characters (openssl rand -hex 32)")
		}
	}
	if c.AuditHMACKey == "" {
		if weak {
			warn = append(warn, "AUDIT_HMAC_KEY is not set: the audit chain key is derived from SESSION_SECRET (demo and dev only)")
		} else {
			fatal = append(fatal, "AUDIT_HMAC_KEY is required: it keys the audit hash chain (openssl rand -hex 32)")
		}
	}
	return fatal, warn
}

// DeriveKey returns a 32-byte key for one purpose from SESSION_SECRET (HKDF-SHA256, the label is the info string).
// Different labels give unrelated keys, so a token minted for one purpose cannot verify for another.
func DeriveKey(secret, label string) []byte {
	k, err := hkdf.Key(sha256.New, []byte(secret), []byte("preflight/v1"), label, 32)
	if err != nil {
		panic(err) // only for an absurd output length
	}
	return k
}

// FillAuditKey derives the audit chain key from the session secret when none is set (only reachable in demo and dev; Check refuses it elsewhere).
func (c *Config) FillAuditKey() {
	if c.AuditHMACKey == "" {
		c.AuditHMACKey = hex.EncodeToString(DeriveKey(c.SessionSecret, "audit-chain"))
	}
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func int64Env(k string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(k)), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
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

// Default daily caps on AI reads; see AIReadCaps.
const (
	DefaultAIReadsPerUserPerDay = 20
	DefaultAIReadsGlobalPerDay  = 200
)

// AIReadCaps returns the per-person and the service-wide daily caps, with the defaults where unset.
func (c Config) AIReadCaps() (perUser, global int) {
	perUser, global = c.AIReadsPerUserPerDay, c.AIReadsGlobalPerDay
	if perUser <= 0 {
		perUser = DefaultAIReadsPerUserPerDay
	}
	if global <= 0 {
		global = DefaultAIReadsGlobalPerDay
	}
	return perUser, global
}
