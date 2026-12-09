package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckRefusesTheDefaultSecretOutsideDemoMode(t *testing.T) {
	good := Config{SessionSecret: "0123456789abcdef0123456789abcdef", AuditHMACKey: "k"}
	fatal, warn := good.Check()
	require.Empty(t, fatal)
	require.Empty(t, warn)

	c := good
	c.SessionSecret = DefaultSessionSecret
	fatal, _ = c.Check()
	require.Len(t, fatal, 1, "the public default secret stops a non-demo start")
	require.Contains(t, fatal[0], "SESSION_SECRET")

	c.DemoMode = true
	fatal, warn = c.Check()
	require.Empty(t, fatal, "demo mode may run with it")
	require.Len(t, warn, 1, "but says so loudly")
	require.Contains(t, warn[0], "SESSION_SECRET")

	c = good
	c.SessionSecret = "short"
	fatal, _ = c.Check()
	require.NotEmpty(t, fatal)
}

func TestCheckRequiresTheAuditKeyOutsideDemoMode(t *testing.T) {
	c := Config{SessionSecret: "0123456789abcdef0123456789abcdef"}
	fatal, _ := c.Check()
	require.Len(t, fatal, 1)
	require.Contains(t, fatal[0], "AUDIT_HMAC_KEY")

	c.DemoMode = true
	fatal, warn := c.Check()
	require.Empty(t, fatal)
	require.Len(t, warn, 1)
	c.FillAuditKey()
	require.Len(t, c.AuditHMACKey, 64)
	again := c
	again.AuditHMACKey = ""
	again.FillAuditKey()
	require.Equal(t, c.AuditHMACKey, again.AuditHMACKey, "derived, so stable across restarts")
}

func TestDeriveKeyIsPerPurpose(t *testing.T) {
	a, b := DeriveKey("s", "session-cookie"), DeriveKey("s", "mcp-confirm")
	require.NotEqual(t, a, b)
	require.Equal(t, a, DeriveKey("s", "session-cookie"))
	require.Len(t, a, 32)
	require.NotEqual(t, a, DeriveKey("t", "session-cookie"))
}

func TestAIReadCapsDefaultAndFromEnv(t *testing.T) {
	t.Setenv("AI_READS_PER_USER_PER_DAY", "")
	t.Setenv("AI_READS_GLOBAL_PER_DAY", "")
	u, g := Load().AIReadCaps()
	require.Equal(t, 20, u)
	require.Equal(t, 200, g)

	t.Setenv("AI_READS_PER_USER_PER_DAY", "5")
	t.Setenv("AI_READS_GLOBAL_PER_DAY", "50")
	u, g = Load().AIReadCaps()
	require.Equal(t, 5, u)
	require.Equal(t, 50, g)

	t.Setenv("AI_READS_PER_USER_PER_DAY", "nonsense")
	t.Setenv("AI_READS_GLOBAL_PER_DAY", "-3")
	u, g = Load().AIReadCaps()
	require.Equal(t, 20, u, "an unusable value falls back to the default rather than switching the cap off")
	require.Equal(t, 200, g)
}

func TestAIModelDefault(t *testing.T) {
	t.Setenv("AI_MODEL", "")
	require.Equal(t, "claude-haiku-5-5", Load().AIModel)
	t.Setenv("AI_MODEL", "claude-opus-5-5")
	require.Equal(t, "claude-opus-5-5", Load().AIModel)
}
