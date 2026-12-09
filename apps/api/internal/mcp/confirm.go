package mcp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Signer issues and checks confirmation tokens. A token binds one user, one request, one decision,
// the exact version and revision hash previewed, and (for reject) the reason. It is the proof that a
// preview was shown to this user; the nonce doubles as the idempotency key for the decision, so
// replaying the same token can never act twice.
type Signer struct {
	key []byte
	TTL time.Duration
	Now func() time.Time
}

func NewSigner(key []byte) *Signer {
	if len(key) < 16 {
		key = make([]byte, 32)
		_, _ = rand.Read(key) // process-local key: tokens do not survive a restart, which is fine
	}
	return &Signer{key: key, TTL: 5 * time.Minute, Now: time.Now}
}

// confirmTyp marks the purpose of the token. The signing key is already separate from the session cookie's, and the
// verifier insists on this value as well, so a token minted for another purpose cannot pass even under the same key.
const confirmTyp = "mcp-confirm"

type tokenClaims struct {
	Typ string `json:"typ"`
	V   int    `json:"v"`
	UID string `json:"u"`
	RID string `json:"r"`
	Dec string `json:"d"`
	Ver int    `json:"n"`
	Rev string `json:"h"`
	RH  string `json:"rh"`
	Nce string `json:"c"`
	Exp int64  `json:"e"`
}

var (
	ErrBadToken     = errors.New("confirmation token is invalid")
	ErrExpiredToken = errors.New("confirmation token expired")
)

func reasonHash(reason string) string {
	h := sha256.Sum256([]byte(strings.TrimSpace(reason)))
	return hex.EncodeToString(h[:8])
}

func (s *Signer) mac(payload []byte) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write(payload)
	return m.Sum(nil)
}

// Issue returns a token and its idempotency key.
func (s *Signer) Issue(userID, requestID, decision string, version int, revision, reason string) (token, idemKey string, exp time.Time) {
	nb := make([]byte, 12)
	_, _ = rand.Read(nb)
	nonce := hex.EncodeToString(nb)
	exp = s.Now().Add(s.TTL)
	c := tokenClaims{Typ: confirmTyp, V: 1, UID: userID, RID: requestID, Dec: decision, Ver: version, Rev: revision, RH: reasonHash(reason), Nce: nonce, Exp: exp.Unix()}
	p, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(p) + "." + base64.RawURLEncoding.EncodeToString(s.mac(p)), "mcp-" + nonce, exp
}

// Verify checks signature, expiry and that the token was issued to this user for this exact
// request, decision and reason. It returns the pinned version, revision and idempotency key.
func (s *Signer) Verify(token, userID, requestID, decision, reason string) (version int, revision, idemKey string, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return 0, "", "", ErrBadToken
	}
	p, e1 := base64.RawURLEncoding.DecodeString(parts[0])
	sig, e2 := base64.RawURLEncoding.DecodeString(parts[1])
	if e1 != nil || e2 != nil || !hmac.Equal(sig, s.mac(p)) {
		return 0, "", "", ErrBadToken
	}
	var c tokenClaims
	if json.Unmarshal(p, &c) != nil || c.V != 1 || c.Typ != confirmTyp {
		return 0, "", "", ErrBadToken
	}
	same := subtle.ConstantTimeCompare([]byte(c.UID), []byte(userID)) == 1 &&
		c.RID == requestID && c.Dec == decision && c.RH == reasonHash(reason)
	if !same {
		return 0, "", "", ErrBadToken
	}
	if s.Now().Unix() > c.Exp {
		return 0, "", "", ErrExpiredToken
	}
	return c.Ver, c.Rev, "mcp-" + c.Nce, nil
}
