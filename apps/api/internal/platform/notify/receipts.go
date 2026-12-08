package notify

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Receipts record who opened a request: the requester sees "Daniel opened this 14:02".
// Sources: the confirm screen open, the request view, and an explicit "seen" call.
type Receipts struct{ Pool *pgxpool.Pool }

// Record upserts a receipt. The first open time is kept; later opens bump the counter. Returns true on the first open.
func (r *Receipts) Record(ctx context.Context, requestID, userID, via string) (bool, error) {
	var seen int
	err := r.Pool.QueryRow(ctx, `
INSERT INTO read_receipts (request_id, user_id, via) VALUES ($1,$2,$3)
ON CONFLICT (request_id, user_id) DO UPDATE SET last_seen_at = now(), seen_count = read_receipts.seen_count + 1
RETURNING seen_count`, requestID, userID, via).Scan(&seen)
	if err != nil {
		return false, err
	}
	// Mark this person's unread approval notifications for the request as read.
	_, _ = r.Pool.Exec(ctx, `UPDATE notifications SET status='read', read_at = now() WHERE request_id=$1 AND recipient_id=$2 AND status='sent' AND channel='inapp'`, requestID, userID)
	return seen == 1, nil
}

type Receipt struct {
	UserID     string     `json:"user_id"`
	Name       string     `json:"name"`
	StepKind   string     `json:"step_kind"`
	NotifiedAt *time.Time `json:"notified_at"`
	FirstSeen  *time.Time `json:"first_seen_at"`
	LastSeen   *time.Time `json:"last_seen_at"`
	Via        *string    `json:"via"`
	SeenCount  int        `json:"seen_count"`
}

// List returns one row per approver of the current revision: when they were told and when they first opened it.
func (r *Receipts) List(ctx context.Context, requestID string) ([]Receipt, error) {
	rows, err := r.Pool.Query(ctx, `
SELECT u.id::text, u.display_name, s.kind,
  (SELECT min(sent_at) FROM notifications n WHERE n.request_id = s.request_id AND n.recipient_id = u.id AND n.channel = 'email' AND n.status IN ('sent','read')),
  rr.first_seen_at, rr.last_seen_at, rr.via, COALESCE(rr.seen_count, 0)
FROM approval_steps s
JOIN users u ON u.id = s.approver_id
LEFT JOIN read_receipts rr ON rr.request_id = s.request_id AND rr.user_id = u.id
WHERE s.request_id = $1 AND s.status <> 'superseded'
  AND s.revision_id = (SELECT current_revision_id FROM requests WHERE id = $1)
ORDER BY s.seq`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Receipt{}
	for rows.Next() {
		var x Receipt
		if err := rows.Scan(&x.UserID, &x.Name, &x.StepKind, &x.NotifiedAt, &x.FirstSeen, &x.LastSeen, &x.Via, &x.SeenCount); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
