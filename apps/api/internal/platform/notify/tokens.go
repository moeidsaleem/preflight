package notify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// TokenIssuer mints the single-use confirm-link token for a step. The core lane owns validation;
// the default implementation writes action_tokens(token_hash = hex sha256 of the raw token).
type TokenIssuer interface {
	Issue(ctx context.Context, tx pgx.Tx, stepID, userID string, ttl time.Duration) (raw string, err error)
}

type PGTokens struct{}

func (PGTokens) Issue(ctx context.Context, tx pgx.Tx, stepID, userID string, ttl time.Duration) (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	raw := base64.RawURLEncoding.EncodeToString(buf[:])
	sum := sha256.Sum256([]byte(raw))
	tag, err := tx.Exec(ctx, `
INSERT INTO action_tokens (token_hash, request_id, step_id, revision_id, user_id, intent, expires_at)
SELECT $1, s.request_id, s.id, s.revision_id, $3, 'open', now() + make_interval(secs => $4) FROM approval_steps s WHERE s.id = $2`,
		hex.EncodeToString(sum[:]), stepID, userID, ttl.Seconds())
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", fmt.Errorf("step %s not found for token", stepID)
	}
	return raw, nil
}
