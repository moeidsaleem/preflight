package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
)

type SpendRow struct {
	Key          string            `json:"key"`
	Label        string            `json:"label"`
	Count        int               `json:"count"`
	CommittedUSD int64             `json:"total_usd_minor"`
	ApprovedUSD  int64             `json:"approved_usd_minor"`
	PendingUSD   int64             `json:"pending_usd_minor"`
	PaidUSD      int64             `json:"paid_usd_minor"`
	BudgetUSD    *int64            `json:"budget_usd_minor,omitempty"`
	Filter       map[string]string `json:"filter,omitempty"`
}

type SeriesPoint struct {
	Month        string `json:"month"`
	SubmittedUSD int64  `json:"submitted_usd_minor"`
	ApprovedUSD  int64  `json:"approved_usd_minor"`
	PaidUSD      int64  `json:"paid_usd_minor"`
}

type DashboardSummary struct {
	Totals struct {
		PendingUSD   int64   `json:"pending_usd_minor"`
		ApprovedUSD  int64   `json:"approved_usd_minor"`
		PaidUSD      int64   `json:"paid_usd_minor"`
		RequestCount int     `json:"request_count"`
		MedianHours  float64 `json:"median_hours_to_approve"`
		OverdueCount int     `json:"overdue_count"`
		FlaggedCount int     `json:"flagged_count"`
		ITUSD        int64   `json:"it_usd_minor"`
	} `json:"totals"`
	Series      []SeriesPoint `json:"series"`
	Breakdown   []SpendRow    `json:"breakdown"`
	AriaSummary string        `json:"aria_summary"`
	GroupBy     string        `json:"group_by"`
}

const liveStatuses = `('submitted','in_review','approved','revision_pending','invoiced','paid','closed')`

func (a *App) DashboardSummary(ctx context.Context, viewer User, from, to *time.Time, groupBy string) (DashboardSummary, error) {
	var d DashboardSummary
	vis := visibleSQL(viewerOf(viewer))
	args := []any{viewer.ID, a.Clock.Now()}
	period := ""
	if from != nil {
		args = append(args, *from)
		period += fmt.Sprintf(" AND COALESCE(f.submitted_at, f.created_at) >= $%d", len(args))
	}
	if to != nil {
		args = append(args, to.Add(24*time.Hour))
		period += fmt.Sprintf(" AND COALESCE(f.submitted_at, f.created_at) < $%d", len(args))
	}
	base := `FROM request_facts f JOIN categories c ON c.id = f.category_id WHERE f.status IN ` + liveStatuses + ` AND ` + vis + period
	err := a.Q(ctx).QueryRow(ctx, `SELECT count(*),
  COALESCE(sum(f.total_usd_minor) FILTER (WHERE f.status IN ('submitted','in_review')),0),
  COALESCE(sum(f.total_usd_minor) FILTER (WHERE f.status IN ('approved','revision_pending','invoiced','paid','closed')),0),
  COALESCE(sum(f.paid_usd_minor) FILTER (WHERE f.status IN ('paid','closed')),0),
  count(*) FILTER (WHERE f.split_flag OR f.after_the_fact),
  COALESCE(sum(f.total_usd_minor) FILTER (WHERE c.is_it),0),
  COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM (f.approved_at - f.submitted_at))/3600) FILTER (WHERE f.approved_at IS NOT NULL AND f.submitted_at IS NOT NULL),0)
`+base, args...).Scan(&d.Totals.RequestCount, &d.Totals.PendingUSD, &d.Totals.ApprovedUSD, &d.Totals.PaidUSD, &d.Totals.FlaggedCount, &d.Totals.ITUSD, &d.Totals.MedianHours)
	if err != nil {
		return d, err
	}
	err = a.Q(ctx).QueryRow(ctx, `SELECT count(*) FROM approval_steps s JOIN request_facts f ON f.id=s.request_id JOIN requests r ON r.id=s.request_id AND r.current_revision_id=s.revision_id
WHERE s.status='pending' AND s.due_at < $2::timestamptz AND `+vis, viewer.ID, a.Clock.Now()).Scan(&d.Totals.OverdueCount)
	if err != nil {
		return d, err
	}
	d.Series = []SeriesPoint{}
	rows, err := a.Q(ctx).Query(ctx, `
WITH m AS (
  SELECT date_trunc('month', f.submitted_at)::date AS month, f.total_usd_minor AS submitted, 0::bigint AS approved, 0::bigint AS paid FROM request_facts f WHERE f.submitted_at IS NOT NULL AND f.status IN `+liveStatuses+` AND `+vis+`
  UNION ALL
  SELECT date_trunc('month', f.approved_at)::date, 0, f.total_usd_minor, 0 FROM request_facts f WHERE f.approved_at IS NOT NULL AND f.status IN ('approved','revision_pending','invoiced','paid','closed') AND `+vis+`
  UNION ALL
  SELECT date_trunc('month', f.paid_at)::date, 0, 0, f.paid_usd_minor FROM request_facts f WHERE f.paid_at IS NOT NULL AND f.status IN ('paid','closed') AND `+vis+`
) SELECT month::text, sum(submitted), sum(approved), sum(paid) FROM m GROUP BY month ORDER BY month`, viewer.ID, a.Clock.Now())
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(&p.Month, &p.SubmittedUSD, &p.ApprovedUSD, &p.PaidUSD); err != nil {
			rows.Close()
			return d, err
		}
		d.Series = append(d.Series, p)
	}
	rows.Close()
	d.GroupBy = groupBy
	if d.Breakdown, err = a.spendBreakdown(ctx, viewer, groupBy, period, args); err != nil {
		return d, err
	}
	top := ""
	if len(d.Breakdown) > 0 {
		top = fmt.Sprintf(" Largest %s: %s at %s.", groupBy, d.Breakdown[0].Label, money.FormatWhole(money.USD(d.Breakdown[0].CommittedUSD)))
	}
	d.AriaSummary = fmt.Sprintf("%d requests. Pending %s, approved %s, paid %s.%s", d.Totals.RequestCount, money.FormatWhole(money.USD(d.Totals.PendingUSD)),
		money.FormatWhole(money.USD(d.Totals.ApprovedUSD)), money.FormatWhole(money.USD(d.Totals.PaidUSD)), top)
	return d, nil
}

// spendBreakdown groups the same rows the headline totals use, so every table adds up to the totals and to the map.
func (a *App) spendBreakdown(ctx context.Context, viewer User, groupBy, period string, args []any) ([]SpendRow, error) {
	var keyExpr, labelJoin, labelExpr, filterKey, extra string
	switch groupBy {
	case "department":
		keyExpr, labelJoin, labelExpr, filterKey = "COALESCE(f.department_id::text,'none')", "LEFT JOIN departments g ON g.id=f.department_id", "COALESCE(g.name,'No department')", "department"
	case "project":
		keyExpr, labelJoin, labelExpr, filterKey, extra = "COALESCE(f.project_id::text,'none')", "LEFT JOIN projects g ON g.id=f.project_id", "COALESCE(g.name,'Not tagged to a project')", "project", " AND (g.kind='project' OR g.kind IS NULL)"
	case "trip":
		keyExpr, labelJoin, labelExpr, filterKey, extra = "g.id::text", "JOIN projects g ON g.id=f.project_id", "g.name", "project", " AND g.kind='trip'"
	case "site":
		keyExpr, labelJoin, labelExpr, filterKey = "COALESCE(f.site_id::text,'none')", "LEFT JOIN sites g ON g.id=f.site_id", "COALESCE(g.name,'No site')", "site"
	default:
		groupBy, filterKey = "category", "category"
		keyExpr, labelJoin, labelExpr = "f.category_id::text", "JOIN categories g ON g.id=f.category_id", "g.name"
	}
	q := `SELECT ` + keyExpr + `, ` + labelExpr + `, count(*),
 COALESCE(sum(f.total_usd_minor),0),
 COALESCE(sum(f.total_usd_minor) FILTER (WHERE f.status IN ('approved','revision_pending','invoiced','paid','closed')),0),
 COALESCE(sum(f.total_usd_minor) FILTER (WHERE f.status IN ('submitted','in_review')),0),
 COALESCE(sum(f.paid_usd_minor) FILTER (WHERE f.status IN ('paid','closed')),0)
FROM request_facts f ` + labelJoin + ` WHERE f.status IN ` + liveStatuses + ` AND ` + visibleSQL(viewerOf(viewer)) + period + extra + `
GROUP BY 1, 2 ORDER BY 4 DESC, 2`
	rows, err := a.Q(ctx).Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SpendRow{}
	for rows.Next() {
		var r SpendRow
		if err := rows.Scan(&r.Key, &r.Label, &r.Count, &r.CommittedUSD, &r.ApprovedUSD, &r.PendingUSD, &r.PaidUSD); err != nil {
			return nil, err
		}
		if r.Key != "none" {
			r.Filter = map[string]string{filterKey: r.Key}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type Brief struct {
	Sentence string `json:"sentence"`
	Counts   struct {
		WaitingForMe        int   `json:"waiting_for_me"`
		MyOpen              int   `json:"my_open"`
		ApprovedThisWeekUSD int64 `json:"approved_this_week_usd_minor"`
		Overdue             int   `json:"overdue"`
	} `json:"counts"`
}

// MorningBrief builds one sentence from the numbers. No model involved.
func (a *App) MorningBrief(ctx context.Context, viewer User) (Brief, error) {
	var b Brief
	now := a.Clock.Now()
	var oldest *time.Time
	err := a.Q(ctx).QueryRow(ctx, `
SELECT count(*), min(s.activated_at), count(*) FILTER (WHERE s.due_at < $2::timestamptz)
FROM approval_steps s JOIN requests r ON r.id=s.request_id AND r.current_revision_id=s.revision_id
WHERE s.status='pending' AND r.status IN ('submitted','in_review','revision_pending') AND (s.approver_id=$1::uuid OR s.escalated_to=$1::uuid
  OR EXISTS (SELECT 1 FROM delegations d JOIN delegation_allowed al ON al.delegator_id=d.delegator_id AND al.delegate_id=d.delegate_id
     WHERE d.delegator_id=s.approver_id AND d.delegate_id=$1::uuid AND d.revoked_at IS NULL AND d.starts_at<=$2::timestamptz AND d.ends_at>$2::timestamptz))`,
		viewer.ID, now).Scan(&b.Counts.WaitingForMe, &oldest, &b.Counts.Overdue)
	if err != nil {
		return b, err
	}
	if err := a.Q(ctx).QueryRow(ctx, `SELECT count(*) FROM requests WHERE requester_id=$1::uuid AND status IN ('draft','submitted','in_review','changes_requested','revision_pending')`, viewer.ID).Scan(&b.Counts.MyOpen); err != nil {
		return b, err
	}
	if err := a.Q(ctx).QueryRow(ctx, `SELECT COALESCE(sum(f.total_usd_minor),0) FROM request_facts f WHERE f.approved_at >= $2::timestamptz - interval '7 days' AND f.status IN ('approved','revision_pending','invoiced','paid','closed') AND `+visibleSQL(viewerOf(viewer)),
		viewer.ID, now).Scan(&b.Counts.ApprovedThisWeekUSD); err != nil {
		return b, err
	}
	hour := now.In(a.viewerLocation(ctx, viewer)).Hour()
	greet := "Good morning"
	switch {
	case hour >= 18:
		greet = "Good evening"
	case hour >= 12:
		greet = "Good afternoon"
	}
	first := strings.Fields(viewer.Name)[0]
	parts := []string{}
	switch n := b.Counts.WaitingForMe; {
	case n == 0:
		parts = append(parts, "Nothing needs you")
	case n == 1:
		parts = append(parts, "1 request needs you"+oldestNote(oldest, now))
	default:
		parts = append(parts, fmt.Sprintf("%d requests need you%s", n, oldestNote(oldest, now)))
	}
	if b.Counts.MyOpen > 0 {
		parts = append(parts, fmt.Sprintf("%d of yours %s still open", b.Counts.MyOpen, map[bool]string{true: "is", false: "are"}[b.Counts.MyOpen == 1]))
	}
	if b.Counts.ApprovedThisWeekUSD > 0 {
		parts = append(parts, fmt.Sprintf("%s approved this week", money.FormatWhole(money.USD(b.Counts.ApprovedThisWeekUSD))))
	}
	b.Sentence = fmt.Sprintf("%s, %s. %s.", greet, first, strings.Join(parts, ". "))
	return b, nil
}

func oldestNote(oldest *time.Time, now time.Time) string {
	if oldest == nil {
		return ""
	}
	h := now.Sub(*oldest).Hours()
	switch {
	case h >= 48:
		return fmt.Sprintf(", the oldest for %d days", int(h/24))
	case h >= 2:
		return fmt.Sprintf(", the oldest for %d hours", int(h))
	}
	return ""
}

func (a *App) viewerLocation(ctx context.Context, viewer User) *time.Location {
	var tz string
	if viewer.SiteID != "" {
		_ = a.Q(ctx).QueryRow(ctx, `SELECT timezone FROM sites WHERE id=$1`, viewer.SiteID).Scan(&tz)
	}
	if loc, err := time.LoadLocation(tz); err == nil && tz != "" {
		return loc
	}
	if loc, err := time.LoadLocation("Asia/Dubai"); err == nil {
		return loc
	}
	return time.UTC
}

type SpendMap struct {
	Sites  []MapSite  `json:"sites"`
	Points []MapPoint `json:"points"`
	Links  []MapLink  `json:"links"`
	Total  int64      `json:"total_usd_minor"`
}

type MapSite struct {
	Site         Site  `json:"site"`
	TotalUSD     int64 `json:"total_usd_minor"`
	RequestCount int   `json:"request_count"`
	PendingCount int   `json:"pending_count"`
}

type MapPoint struct {
	Project Project `json:"project"`
	SiteID  string  `json:"site_id"`
}

type MapLink struct {
	FromSiteID string `json:"from_site_id"`
	ToSiteID   string `json:"to_site_id"`
	USDMinor   int64  `json:"usd_minor"`
	Label      string `json:"label"`
}

// Spend map: sites carry the same totals as the by-site table; trips and projects are points and links.
func (a *App) SpendMap(ctx context.Context, viewer User) (SpendMap, error) {
	m := SpendMap{Sites: []MapSite{}, Points: []MapPoint{}, Links: []MapLink{}}
	sites, err := a.ListSites(ctx)
	if err != nil {
		return m, err
	}
	rows, err := a.Q(ctx).Query(ctx, `SELECT f.site_id::text, count(*), COALESCE(sum(f.total_usd_minor),0), count(*) FILTER (WHERE f.status IN ('submitted','in_review'))
FROM request_facts f WHERE f.status IN `+liveStatuses+` AND f.site_id IS NOT NULL AND `+visibleSQL(viewerOf(viewer))+` GROUP BY 1`, viewer.ID, a.Clock.Now())
	if err != nil {
		return m, err
	}
	tot := map[string]MapSite{}
	for rows.Next() {
		var id string
		var ms MapSite
		if err := rows.Scan(&id, &ms.RequestCount, &ms.TotalUSD, &ms.PendingCount); err != nil {
			rows.Close()
			return m, err
		}
		tot[id] = ms
		m.Total += ms.TotalUSD
	}
	rows.Close()
	for _, s := range sites {
		ms := tot[s.ID]
		ms.Site = s
		m.Sites = append(m.Sites, ms)
	}
	projs, err := a.ListProjects(ctx, viewer, "")
	if err != nil {
		return m, err
	}
	home := map[string]string{}
	rows2, err := a.Q(ctx).Query(ctx, `SELECT p.id::text, COALESCE(u.site_id::text,'') FROM projects p LEFT JOIN users u ON u.id=p.owner_id`)
	if err != nil {
		return m, err
	}
	for rows2.Next() {
		var pid, sid string
		if err := rows2.Scan(&pid, &sid); err != nil {
			rows2.Close()
			return m, err
		}
		home[pid] = sid
	}
	rows2.Close()
	for _, p := range projs {
		if p.SiteID == nil || p.CommittedUSD == 0 {
			continue
		}
		m.Points = append(m.Points, MapPoint{Project: p, SiteID: *p.SiteID})
		if from := home[p.ID]; from != "" && from != *p.SiteID {
			m.Links = append(m.Links, MapLink{FromSiteID: from, ToSiteID: *p.SiteID, USDMinor: p.CommittedUSD, Label: p.Name})
		}
	}
	return m, nil
}
