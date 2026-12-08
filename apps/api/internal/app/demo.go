package app

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// DemoTamper edits one audit row behind the application's back (the trigger is switched off for the moment it takes),
// so Verify visibly fails. DemoUntamper puts the original text back. Both are only reachable in demo mode, by administrators.
func (a *App) DemoTamper(ctx context.Context, actor User) (int64, error) {
	if !a.Cfg.DemoMode {
		return 0, NotFound("demo tools")
	}
	var seq int64
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM demo_tamper)`).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return Conflict("already_tampered", "A row is already altered. Put it back first.")
		}
		var original string
		if err := tx.QueryRow(ctx, `SELECT seq, summary FROM audit_log WHERE action='step.approved' ORDER BY seq DESC OFFSET 1 LIMIT 1`).Scan(&seq, &original); err != nil {
			if err := tx.QueryRow(ctx, `SELECT seq, summary FROM audit_log ORDER BY seq DESC LIMIT 1`).Scan(&seq, &original); err != nil {
				return Conflict("nothing_to_tamper", "There are no audit entries yet")
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO demo_tamper (id, seq, original_summary) VALUES (1,$1,$2)`, seq, original); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE audit_log SET summary = summary || ' (edited by hand)' WHERE seq=$1`, seq); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_update`)
		return err
	})
	return seq, err
}

func (a *App) DemoUntamper(ctx context.Context, actor User) error {
	if !a.Cfg.DemoMode {
		return NotFound("demo tools")
	}
	return a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var seq int64
		var original string
		if err := tx.QueryRow(ctx, `SELECT seq, original_summary FROM demo_tamper WHERE id=1`).Scan(&seq, &original); err != nil {
			if isNoRows(err) {
				return nil
			}
			return err
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE audit_log SET summary=$2 WHERE seq=$1`, seq, original); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_update`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM demo_tamper`)
		return err
	})
}
