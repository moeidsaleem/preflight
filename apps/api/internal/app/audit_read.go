package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const auditCols = `a.seq, a.ts, COALESCE(a.actor_id::text,''), a.actor_role, COALESCE(a.on_behalf_of::text,''), a.action, a.entity_type, COALESCE(a.entity_id::text,''),
 COALESCE(a.request_id::text,''), a.data, a.prev_hash, a.hash, a.summary`

func (a *App) queryAudit(ctx context.Context, snap *Snapshot, where string, args []any, limit int, asc bool) ([]AuditEntry, error) {
	order := "DESC"
	if asc {
		order = "ASC"
	}
	rows, err := a.Q(ctx).Query(ctx, fmt.Sprintf(`SELECT %s FROM audit_log a %s ORDER BY a.seq %s LIMIT %d`, auditCols, where, order, limit), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var actor, onb, ent, rid string
		var role *string
		var data []byte
		if err := rows.Scan(&e.Seq, &e.TS, &actor, &role, &onb, &e.Action, &e.EntityType, &ent, &rid, &data, &e.PrevHash, &e.Hash, &e.Summary); err != nil {
			return nil, err
		}
		e.ActorRole = role
		if actor != "" {
			r := snap.Ref(actor)
			e.Actor = &r
		}
		if onb != "" {
			r := snap.Ref(onb)
			e.OnBehalfOf = &r
		}
		if ent != "" {
			e.EntityID = &ent
		}
		if rid != "" {
			e.RequestID = &rid
		}
		e.Data = json.RawMessage(data)
		out = append(out, e)
	}
	return out, rows.Err()
}

type AuditFilter struct {
	RequestID string
	ActorID   string
	Action    string
	Q         string
	From, To  *time.Time
	After     int64
	Limit     int
}

// MaxAuditRows is the most rows one audit search or export page reads.
const MaxAuditRows = 1000

// MaxExportRows caps one CSV export; the response says when it was cut (X-Export-Truncated) and the filters narrow it.
var MaxExportRows = 20000

type AuditPage struct {
	Items []AuditEntry `json:"items"`
	Next  *int64       `json:"next"`
	// Scanned is how many log rows this call read, which with a text search is more than the matches returned.
	Scanned int `json:"scanned"`
}

// SearchAudit lists the log. Rows about a sensitive request the viewer may not read keep who, what and when,
// but lose their detail: the trail stays complete for auditors without exposing the content.
func (a *App) SearchAudit(ctx context.Context, viewer User, f AuditFilter) (AuditPage, error) {
	if !viewer.Has("finance") && !viewer.Has("coo") && !viewer.Has("admin") && !viewer.Has("auditor") {
		return AuditPage{}, Forbidden("The audit log is for Finance, the COO, administrators and auditors")
	}
	if f.Limit <= 0 {
		f.Limit = 100
	}
	if f.Limit > MaxAuditRows {
		f.Limit = MaxAuditRows
	}
	snap, err := a.Snapshot(ctx)
	if err != nil {
		return AuditPage{}, err
	}
	// The text search runs on what this viewer is shown, never on the stored summary: matching the original would let
	// a viewer probe a sensitive request they cannot read ("amount 48000") and learn from which rows come back.
	q := strings.ToLower(trimmed(f.Q))
	f.Q = ""
	where, args := auditWhere(f)
	// One call reads at most MaxAuditRows rows. With a text search the rows read are the ones before the page is cut down to
	// the matches, so a search over a long log comes back in several calls: `next` continues from the last row examined.
	batch := f.Limit + 1
	if q != "" {
		batch = MaxAuditRows
	}
	w, as := where, append([]any{}, args...)
	if f.After > 0 {
		as = append(as, f.After)
		w += fmt.Sprintf(" AND a.seq < $%d", len(as))
	}
	items, err := a.queryAudit(ctx, snap, "WHERE "+w, as, batch, false)
	if err != nil {
		return AuditPage{}, err
	}
	a.redactAudit(ctx, viewer, snap, items)
	page := AuditPage{Scanned: len(items)}
	for _, it := range items {
		if q == "" || strings.Contains(strings.ToLower(it.Summary), q) {
			page.Items = append(page.Items, it)
		}
	}
	if page.Items == nil {
		page.Items = []AuditEntry{}
	}
	switch {
	case len(page.Items) > f.Limit:
		page.Items = page.Items[:f.Limit]
		n := page.Items[len(page.Items)-1].Seq
		page.Next = &n
	case q != "" && len(items) == batch:
		n := items[len(items)-1].Seq
		page.Next = &n
	}
	return page, nil
}

func auditWhere(f AuditFilter) (string, []any) {
	where := []string{"true"}
	var args []any
	add := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	if f.RequestID != "" && validUUID(f.RequestID) {
		where = append(where, "a.request_id = "+add(f.RequestID)+"::uuid")
	}
	if f.ActorID != "" && validUUID(f.ActorID) {
		where = append(where, "(a.actor_id = "+add(f.ActorID)+"::uuid OR a.on_behalf_of = $"+fmt.Sprint(len(args))+"::uuid)")
	}
	if f.Action != "" {
		where = append(where, "a.action LIKE "+add(likeEscape(f.Action)+"%"))
	}
	if q := trimmed(f.Q); q != "" {
		where = append(where, "lower(a.summary) LIKE "+add("%"+likeEscape(strings.ToLower(q))+"%"))
	}
	if f.From != nil {
		where = append(where, "a.ts >= "+add(*f.From))
	}
	if f.To != nil {
		where = append(where, "a.ts <= "+add(*f.To))
	}
	return strings.Join(where, " AND "), args
}

func (a *App) redactAudit(ctx context.Context, viewer User, snap *Snapshot, items []AuditEntry) {
	cache := map[string]bool{}
	for i := range items {
		rid := ""
		if items[i].RequestID != nil {
			rid = *items[i].RequestID
		}
		if rid == "" {
			continue
		}
		vis, seen := cache[rid]
		if !seen {
			r, err := a.loadRequestRow(ctx, rid)
			if err != nil {
				cache[rid] = true
				continue
			}
			if !r.Sensitive {
				vis = true
			} else {
				ok, _ := a.canViewRequest(ctx, viewer, rid)
				vis = ok
			}
			cache[rid] = vis
		}
		if !vis {
			items[i].Data = json.RawMessage(`{"redacted":true}`)
			items[i].Summary = items[i].Actor.nameOr("Someone") + " acted on a restricted request"
		}
	}
}

func (u *UserRef) nameOr(def string) string {
	if u == nil {
		return def
	}
	return u.DisplayName
}

// ExportAuditCSV writes the filtered log for auditors, newest first. It reads at most MaxExportRows log rows; the second
// result is true when the export was cut there (narrow it with from and to, or export in pieces).
func (a *App) ExportAuditCSV(ctx context.Context, viewer User, f AuditFilter) ([][]string, bool, error) {
	f.Limit = MaxAuditRows
	rows := [][]string{{"seq", "time_utc", "actor", "on_behalf_of", "role", "action", "entity", "request", "summary", "prev_hash", "hash"}}
	scanned := 0
	for {
		p, err := a.SearchAudit(ctx, viewer, f)
		if err != nil {
			return nil, false, err
		}
		scanned += p.Scanned
		for _, e := range p.Items {
			num := ""
			if e.RequestID != nil {
				_ = a.Q(ctx).QueryRow(ctx, `SELECT number FROM requests WHERE id=$1`, *e.RequestID).Scan(&num)
			}
			role := ""
			if e.ActorRole != nil {
				role = *e.ActorRole
			}
			rows = append(rows, []string{fmt.Sprint(e.Seq), e.TS.UTC().Format(time.RFC3339), e.Actor.nameOr("System"), e.OnBehalfOf.nameOr(""), role, e.Action, e.EntityType, num, e.Summary, e.PrevHash, e.Hash})
		}
		if p.Next == nil {
			return rows, false, nil
		}
		if scanned >= MaxExportRows {
			return rows, true, nil
		}
		f.After = *p.Next
	}
}
