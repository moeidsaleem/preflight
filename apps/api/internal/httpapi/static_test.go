package httpapi

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInlineBootScriptIsAllowedByHashAndNothingElse(t *testing.T) {
	idx := `<!doctype html><html><head><script>(function(){var t=1})();</script></head><body><script type="module" src="/src/main.tsx"></script><script>alert(1)</script></body></html>`
	allowInlineScripts([]byte(idx))
	csp := currentCSP()
	require.Equal(t, 2, strings.Count(csp, "sha256-"), "the two inline scripts that were in the built page, by hash")
	require.NotContains(t, csp, "script-src 'self' 'unsafe-inline'", "no blanket inline scripts")
	require.Contains(t, csp, "script-src 'self' 'sha256-")
	allowInlineScripts([]byte(`<html><script src="/a.js"></script></html>`))
	require.NotContains(t, currentCSP(), "sha256-")
}
