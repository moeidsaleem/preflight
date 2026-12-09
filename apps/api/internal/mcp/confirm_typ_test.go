package mcp

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A payload that names another purpose is refused even when it is signed with the very same key.
func TestConfirmTokenOfAnotherTypeIsRefused(t *testing.T) {
	s := NewSigner([]byte("0123456789abcdef0123456789abcdef"))
	tok, _, _ := s.Issue("u1", "r1", "approve", 2, "rev", "")
	_, _, _, err := s.Verify(tok, "u1", "r1", "approve", "")
	require.NoError(t, err)

	forge := func(typ string) string {
		c := tokenClaims{Typ: typ, V: 1, UID: "u1", RID: "r1", Dec: "approve", Ver: 2, Rev: "rev", RH: reasonHash(""), Nce: "n", Exp: time.Now().Add(time.Minute).Unix()}
		p, _ := json.Marshal(c)
		return base64.RawURLEncoding.EncodeToString(p) + "." + base64.RawURLEncoding.EncodeToString(s.mac(p))
	}
	_, _, _, err = s.Verify(forge(confirmTyp), "u1", "r1", "approve", "")
	require.NoError(t, err, "control: the forge helper produces a valid token")
	for _, typ := range []string{"", "pf-session", "pf-oidc-flow"} {
		_, _, _, err = s.Verify(forge(typ), "u1", "r1", "approve", "")
		require.ErrorIs(t, err, ErrBadToken, "typ %q", typ)
	}
}
