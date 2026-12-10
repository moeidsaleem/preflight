package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/policy"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

// ApplyUpgrades brings a database that is already running version 1 to the version 2 rules. It runs at start-up, after
// the schema migrations and before the API serves, and writes through the audit chain so every change is on the record.
// It is a no-op on an empty database. Closing pending revisions runs on every start, so one written by a version 1
// instance still serving during the switch is not stranded; the rest happens once, keyed on the delegate cap.
//
// Decided requests are never rewritten. What it does to things still open is written down in docs/changelog.md.
func (a *App) ApplyUpgrades(ctx context.Context) error {
	return a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7002)`); err != nil {
			return err
		}
		var version int
		var raw []byte
		err := tx.QueryRow(ctx, `SELECT version, config FROM policies ORDER BY version DESC LIMIT 1`).Scan(&version, &raw)
		if isNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := a.upgradeRevisions(ctx, tx); err != nil {
			return err
		}
		var keys map[string]any
		if err := json.Unmarshal(raw, &keys); err != nil {
			return err
		}
		if _, done := keys["delegate_cap_usd_minor"]; done {
			return nil
		}
		for _, step := range []func(context.Context, pgx.Tx) error{
			func(ctx context.Context, tx pgx.Tx) error { return a.upgradePolicy(ctx, tx, version, raw) },
			a.upgradeRates, a.upgradeITApprover, a.upgradeDelegations,
		} {
			if err := step(ctx, tx); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *App) system(ctx context.Context, tx pgx.Tx, action, entity, id, requestID, summary string, data map[string]any) error {
	return a.Audit(ctx, tx, AuditInput{Action: action, EntityType: entity, EntityID: id, RequestID: requestID, Summary: summary, Data: data})
}

// upgradePolicy publishes a new version. Timing and split settings carry over; the thresholds are the answered ones.
func (a *App) upgradePolicy(ctx context.Context, tx pgx.Tx, from int, raw []byte) error {
	var cfg policy.Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	d := policy.Defaults()
	cfg.COOThresholdUSDMinor, cfg.TravelThresholdUSDMinor = d.COOThresholdUSDMinor, d.TravelThresholdUSDMinor
	cfg.HoldToConfirmUSDMinor, cfg.DelegateCapUSDMinor = d.HoldToConfirmUSDMinor, d.DelegateCapUSDMinor
	out, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	note := "Version 2 rules: COO from 5,000 USD, travel from 2,000 USD, no tolerance after approval, cover limit 25,000 USD"
	if _, err := tx.Exec(ctx, `INSERT INTO policies (version, effective_from, note, config) VALUES ($1,$2,$3,$4::jsonb)`, from+1, a.Clock.Now(), note, string(out)); err != nil {
		return err
	}
	return a.system(ctx, tx, "policy.created", "policy", "", "", fmt.Sprintf("The upgrade published approval policy v%d", from+1),
		map[string]any{"version": from + 1, "coo_threshold_usd_minor": cfg.COOThresholdUSDMinor, "travel_threshold_usd_minor": cfg.TravelThresholdUSDMinor,
			"delegate_cap_usd_minor": cfg.DelegateCapUSDMinor, "note": note})
}

// upgradeRates turns, for each currency, the latest daily rate of the most recent month that has ended into that
// month's month-end rate. A rate from the month still running is never passed off as an earlier one: a currency with
// nothing older gets none, and Finance publishes it.
func (a *App) upgradeRates(ctx context.Context, tx pgx.Tx) error {
	now := a.Clock.Now().UTC()
	firstOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	tag, err := tx.Exec(ctx, `INSERT INTO fx_rates (currency, usd_per_unit, as_of)
SELECT DISTINCT ON (currency) currency, usd_per_unit, (date_trunc('month', as_of) + interval '1 month - 1 day')::date
FROM fx_rates WHERE as_of < $1::date ORDER BY currency, as_of DESC
ON CONFLICT (currency, as_of) DO NOTHING`, firstOfMonth)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return a.system(ctx, tx, "fx.rate_set", "fx_rate", "", "", "The upgrade published month-end rates from the latest rates on file for months that have ended",
		map[string]any{"currencies": tag.RowsAffected()})
}

// upgradeRevisions closes revisions of approved requests that were still waiting: under the new rule an increase is a
// new request. The approved amount stands.
func (a *App) upgradeRevisions(ctx context.Context, tx pgx.Tx) error {
	type open struct{ id, number, rev string }
	list, err := collect(ctx, tx, func(r pgx.Rows, o *open) error { return r.Scan(&o.id, &o.number, &o.rev) },
		`SELECT id::text, number, current_revision_id::text FROM requests WHERE status='revision_pending' ORDER BY number FOR UPDATE`)
	if err != nil {
		return err
	}
	for _, o := range list {
		if _, err := tx.Exec(ctx, `UPDATE request_revisions SET status='withdrawn' WHERE id=$1`, o.rev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='superseded' WHERE revision_id=$1 AND status IN ('waiting','pending')`, o.rev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE requests SET status='approved', current_revision_id=approved_revision_id, version=version+1, updated_at=$2 WHERE id=$1`, o.id, a.Clock.Now()); err != nil {
			return err
		}
		if err := a.system(ctx, tx, "revision.withdrawn", "request_revision", o.rev, o.id,
			fmt.Sprintf("The upgrade closed the pending revision of %s; the approved amount stands. A higher amount needs a new linked request.", o.number),
			map[string]any{"reason": "no tolerance after approval"}); err != nil {
			return err
		}
	}
	return nil
}

// upgradeITApprover takes the IT approver role away and moves IT steps nobody has decided to the COO.
func (a *App) upgradeITApprover(ctx context.Context, tx pgx.Tx) error {
	tag, err := tx.Exec(ctx, `UPDATE users SET roles=array_remove(roles,'it_approver'), updated_at=now() WHERE 'it_approver'=ANY(roles)`)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		if err := a.system(ctx, tx, "user.updated", "user", "", "", "The upgrade removed the IT approver role: the COO approves IT items",
			map[string]any{"people": tag.RowsAffected()}); err != nil {
			return err
		}
	}
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return err
	}
	coo, ok := snap.First("coo")
	if !ok {
		return nil
	}
	type step struct{ id, request, number, rev, requester, owner, approver, status string }
	list, err := collect(ctx, tx, func(r pgx.Rows, s *step) error {
		return r.Scan(&s.id, &s.request, &s.number, &s.rev, &s.requester, &s.owner, &s.approver, &s.status)
	}, `SELECT s.id::text, r.id::text, r.number, s.revision_id::text, r.requester_id::text, r.owner_id::text, s.approver_id::text, s.status
FROM approval_steps s JOIN requests r ON r.id=s.request_id AND r.current_revision_id=s.revision_id
WHERE s.kind='it' AND s.status IN ('waiting','pending') AND r.status IN ('submitted','in_review') ORDER BY r.number FOR UPDATE`)
	if err != nil {
		return err
	}
	for _, s := range list {
		to := coo
		if to.ID == s.requester || to.ID == s.owner { // nobody approves their own request
			fallback, ok, err := a.headOfFinance(ctx, snap)
			if err != nil {
				return err
			}
			if !ok || fallback.ID == s.requester || fallback.ID == s.owner {
				continue
			}
			to = fallback
		}
		if to.ID == s.approver {
			continue
		}
		if err := a.moveITStep(ctx, tx, s.request, s.rev, s.id, s.status, to.ID); err != nil {
			return err
		}
		if err := a.system(ctx, tx, "step.reassigned", "approval_step", s.id, s.request, fmt.Sprintf("The upgrade moved the IT approval of %s to %s", s.number, to.Name),
			map[string]any{"from": s.approver, "to": to.ID}); err != nil {
			return err
		}
	}
	return nil
}

// moveITStep gives an open IT step to its new approver, keeping "nobody is asked twice".
func (a *App) moveITStep(ctx context.Context, tx pgx.Tx, requestID, revID, stepID, status, to string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM step_escalations WHERE step_id=$1`, stepID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_steps SET approver_id=$2, why='The COO approves every IT item, whatever the amount',
  substituted_for=NULL, escalated_at=NULL, escalated_to=NULL, reminded_at=NULL, reminder_count=0, read_at=NULL WHERE id=$1`, stepID, to); err != nil {
		return err
	}
	var earlier string
	err := tx.QueryRow(ctx, `SELECT id::text FROM approval_steps WHERE revision_id=$1 AND approver_id=$2 AND id<>$3 AND status IN ('approved','pending','waiting')
AND seq < (SELECT seq FROM approval_steps WHERE id=$3) ORDER BY seq LIMIT 1`, revID, to, stepID).Scan(&earlier)
	switch {
	case err == nil: // they already approve earlier in this route
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='skipped', skip_reason='The same person already approves earlier', activated_at=NULL, due_at=NULL WHERE id=$1`, stepID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE approval_steps SET covers_step_ids=array_append(covers_step_ids,$2::uuid) WHERE id=$1`, earlier, stepID); err != nil {
			return err
		}
	case isNoRows(err): // a later step of theirs is covered by this one
		if _, err := tx.Exec(ctx, `WITH later AS (
  UPDATE approval_steps SET status='skipped', skip_reason='The same person already approves earlier'
  WHERE revision_id=$1 AND approver_id=$2 AND id<>$3 AND status='waiting' RETURNING id)
UPDATE approval_steps SET covers_step_ids = covers_step_ids || COALESCE((SELECT array_agg(id) FROM later),'{}') WHERE id=$3`, revID, to, stepID); err != nil {
			return err
		}
	default:
		return err
	}
	if status != "pending" {
		return nil
	}
	// the step was waiting for a decision: activate whatever now is, and tell that person
	var next, kind, approver, current string
	err = tx.QueryRow(ctx, `SELECT id::text, kind, approver_id::text, status FROM approval_steps WHERE revision_id=$1 AND status IN ('pending','waiting') ORDER BY seq LIMIT 1`, revID).
		Scan(&next, &kind, &approver, &current)
	done := isNoRows(err)
	if err != nil && !done {
		return err
	}
	r, err := a.loadRequestRow(ctx, requestID)
	if err != nil {
		return err
	}
	rev, err := a.loadRevision(ctx, revID)
	if err != nil {
		return err
	}
	pv := 0
	if r.PolicyVersion != nil {
		pv = *r.PolicyVersion
	}
	if done { // the new approver had already approved every step that is left
		now := a.Clock.Now()
		if _, err := tx.Exec(ctx, `UPDATE requests SET status='approved', approved_at=$2, approved_revision_id=current_revision_id, version=version+1, updated_at=$2 WHERE id=$1`, requestID, now); err != nil {
			return err
		}
		if err := a.promoteRevision(ctx, tx, r, rev); err != nil {
			return err
		}
		if err := a.system(ctx, tx, "request.approved", "request", requestID, requestID, r.Number+" is approved: its remaining step was already covered by the COO's approval", map[string]any{"revision_hash": rev.Hash}); err != nil {
			return err
		}
		return a.emit(ctx, tx, cloudevent.RequestApproved, requestID, a.requestRef(r, rev, to, "", pv))
	}
	hours := a.policyForRequest(ctx, r).EscalationHours
	now := a.Clock.Now()
	due := now.Add(time.Duration(hours) * time.Hour)
	if _, err := tx.Exec(ctx, `UPDATE approval_steps SET status='pending', activated_at=$2, due_at=$3 WHERE id=$1`, next, now, due); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE requests SET version=version+1, updated_at=$2 WHERE id=$1`, requestID, now); err != nil {
		return err
	}
	return a.emit(ctx, tx, cloudevent.StepActivated, requestID, cloudevent.StepPayload{RequestRef: a.requestRef(r, rev, "", "", pv), StepID: next, Kind: kind, ApproverID: approver, DueAt: due})
}

// upgradeDelegations ends cover that the old allowed list had made inert, then, newest first, any cover that overlaps
// one already kept: one person at a time. Cover that overlaps nothing that stays is left alone.
func (a *App) upgradeDelegations(ctx context.Context, tx pgx.Tx) error {
	type d struct {
		id, from   string
		start, end time.Time
		allowed    bool
	}
	list, err := collect(ctx, tx, func(r pgx.Rows, x *d) error { return r.Scan(&x.id, &x.from, &x.start, &x.end, &x.allowed) }, `
SELECT d.id::text, d.delegator_id::text, d.starts_at, d.ends_at,
  EXISTS (SELECT 1 FROM delegation_allowed al WHERE al.delegator_id=d.delegator_id AND al.delegate_id=d.delegate_id)
FROM delegations d WHERE d.revoked_at IS NULL AND d.ends_at > $1 ORDER BY d.delegator_id, d.created_at DESC, d.id DESC FOR UPDATE OF d`, a.Clock.Now())
	if err != nil {
		return err
	}
	var kept []d
	for _, x := range list {
		clash := !x.allowed
		for _, k := range kept {
			clash = clash || (k.from == x.from && x.start.Before(k.end) && k.start.Before(x.end))
		}
		if !clash {
			kept = append(kept, x)
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE delegations SET revoked_at=$2 WHERE id=$1`, x.id, a.Clock.Now()); err != nil {
			return err
		}
		if err := a.system(ctx, tx, "delegation.revoked", "delegation", x.id, "", "The upgrade ended cover that did not fit the one-person rule",
			map[string]any{"delegator_id": x.from}); err != nil {
			return err
		}
	}
	return nil
}

func collect[T any](ctx context.Context, tx pgx.Tx, scan func(pgx.Rows, *T) error, query string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
