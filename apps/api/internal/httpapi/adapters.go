package httpapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

// PlatformAudit lets the platform lane write to the same hash chain, inside its own transaction.
func (s *Server) PlatformAudit() ports.AuditFunc {
	return func(ctx context.Context, tx pgx.Tx, e ports.AuditEntry) error {
		var number string
		if e.RequestID != "" {
			_ = tx.QueryRow(ctx, `SELECT number FROM requests WHERE id=$1`, e.RequestID).Scan(&number)
		}
		summary := e.Summary
		if summary == "" {
			summary, _ = e.Data["summary"].(string)
		}
		if summary == "" {
			summary = strings.ToUpper(e.Action[:1]) + strings.ReplaceAll(strings.ReplaceAll(e.Action[1:], ".", " "), "_", " ")
			if number != "" {
				summary += " on " + number
			}
		}
		actor := ""
		if e.ActorID != "" {
			actor = e.ActorID
		}
		return s.App.Audit(ctx, tx, app.AuditInput{ActorID: actor, ActorRole: e.ActorRole, OnBehalfOfID: e.OnBehalfOf, Action: e.Action, EntityType: e.EntityType,
			EntityID: e.EntityID, RequestID: e.RequestID, Summary: summary, Data: e.Data})
	}
}

var _ = fmt.Sprintf
