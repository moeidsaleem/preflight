package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/policy"
)

type Site struct {
	ID       string  `json:"id"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Country  string  `json:"country"`
	Currency string  `json:"currency"`
	Timezone string  `json:"timezone"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	IsHQ     bool    `json:"is_hq"`
}

func (a *App) ListSites(ctx context.Context) ([]Site, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT id::text, code, name, country, currency, timezone, lat, lon, is_hq FROM sites ORDER BY is_hq DESC, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Site{}
	for rows.Next() {
		var s Site
		if err := rows.Scan(&s.ID, &s.Code, &s.Name, &s.Country, &s.Currency, &s.Timezone, &s.Lat, &s.Lon, &s.IsHQ); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

type FxRate struct {
	Currency   string `json:"currency"`
	USDPerUnit string `json:"usd_per_unit"`
	AsOf       string `json:"as_of"` // the last day of the month
	Month      string `json:"month"` // "2026-11"
}

// ListFxRates is the latest published month-end rate per currency: what a request submitted now would lock.
func (a *App) ListFxRates(ctx context.Context) ([]FxRate, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT DISTINCT ON (currency) currency, usd_per_unit::text, as_of::text, to_char(as_of,'YYYY-MM') FROM fx_rates
WHERE as_of <= $1::date AND `+monthEnd+` ORDER BY currency, as_of DESC`, a.Clock.Now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FxRate{}
	for rows.Next() {
		var f FxRate
		if err := rows.Scan(&f.Currency, &f.USDPerUnit, &f.AsOf, &f.Month); err != nil {
			return nil, err
		}
		if r, err := money.ParseRate(f.USDPerUnit); err == nil {
			f.USDPerUnit = r.String()
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// PutFxRate: Finance publishes the month-end rate for a currency. It never touches rates already locked on requests.
func (a *App) PutFxRate(ctx context.Context, actor User, in FxRate) (FxRate, error) {
	if !actor.Has("finance") {
		return FxRate{}, Forbidden("Only Finance can publish exchange rates")
	}
	in.Currency = strings.ToUpper(trimmed(in.Currency))
	rate, err := money.ParseRate(in.USDPerUnit)
	if err != nil || !money.ValidCurrency(in.Currency) || in.Currency == "USD" {
		return FxRate{}, Invalid("Enter a currency and a rate above zero")
	}
	first, err := time.Parse("2006-01", trimmed(in.Month))
	if err != nil {
		return FxRate{}, Invalid("Say which month the rate is for", FieldError{"month", "Months look like 2026-11"})
	}
	end := first.AddDate(0, 1, -1)
	if end.Format("2006-01-02") > a.Clock.Now().UTC().Format("2006-01-02") {
		return FxRate{}, Invalid("That month has not ended yet", FieldError{"month", "Choose a month that has ended"})
	}
	in.AsOf, in.Month = end.Format("2006-01-02"), first.Format("2006-01")
	err = a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fx_rates x JOIN request_revisions v ON v.currency = x.currency AND v.fx_month = x.as_of
  JOIN requests r ON r.id = v.request_id AND r.status <> 'draft'
  WHERE x.currency=$1 AND x.as_of=$3::date AND x.usd_per_unit <> $2::numeric)`, in.Currency, rate.Decimal(), in.AsOf).Scan(&used); err != nil {
			return err
		}
		if used {
			return Conflict("rate_in_use", fmt.Sprintf("Requests already use the %s rate for %s, so it cannot be changed.", first.Format("January 2006"), in.Currency))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fx_rates (currency, usd_per_unit, as_of) VALUES ($1,$2::numeric,$3::date) ON CONFLICT (currency, as_of) DO UPDATE SET usd_per_unit=EXCLUDED.usd_per_unit`, in.Currency, rate.Decimal(), in.AsOf); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "fx.rate_set", EntityType: "fx_rate",
			Summary: fmt.Sprintf("%s published the %s month-end rate for %s: %s USD", actor.Name, first.Format("January 2006"), in.Currency, rate.String()),
			Data:    map[string]any{"currency": in.Currency, "usd_per_unit": rate.String(), "as_of": in.AsOf}})
	})
	in.USDPerUnit = rate.String()
	return in, err
}

func (a *App) ListCategories(ctx context.Context, includeInactive bool) ([]Category, error) {
	q := `SELECT id::text, code, name, is_it, COALESCE(requires_tag,''), active, sort FROM categories`
	if !includeInactive {
		q += ` WHERE active`
	}
	rows, err := a.Q(ctx).Query(ctx, q+` ORDER BY sort, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c categoryRow
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.IsIT, &c.RequiresTag, &c.Active, &c.Sort); err != nil {
			return nil, err
		}
		out = append(out, c.dto())
	}
	return out, rows.Err()
}

// ReplaceCategories is the change test: Tom's list arrives and replaces the placeholder. Categories already used by requests are kept
// (set inactive) so history stays intact; matching codes are updated in place.
func (a *App) ReplaceCategories(ctx context.Context, actor User, in []Category) ([]Category, error) {
	if !actor.Has("admin") {
		return nil, Forbidden("Only an administrator can change the category list")
	}
	if err := a.notWhileCovering(ctx, actor, "the category list"); err != nil {
		return nil, err
	}
	if len(in) == 0 {
		return nil, Invalid("The list cannot be empty")
	}
	seen := map[string]bool{}
	for _, c := range in {
		code := strings.ToUpper(trimmed(c.Code))
		if code == "" || trimmed(c.Name) == "" || seen[code] {
			return nil, Invalid("Each category needs a unique code and a name")
		}
		seen[code] = true
		if c.RequiresTag != nil && *c.RequiresTag != "project" && *c.RequiresTag != "trip" && *c.RequiresTag != "" {
			return nil, Invalid("A category can require a project, a trip or nothing")
		}
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE categories SET active=false`); err != nil {
			return err
		}
		for i, c := range in {
			tag := ""
			if c.RequiresTag != nil {
				tag = *c.RequiresTag
			}
			active := true
			if _, err := tx.Exec(ctx, `
INSERT INTO categories (code, name, is_it, requires_tag, active, sort) VALUES ($1,$2,$3,NULLIF($4,''),$5,$6)
ON CONFLICT (code) DO UPDATE SET name=EXCLUDED.name, is_it=EXCLUDED.is_it, requires_tag=EXCLUDED.requires_tag, active=EXCLUDED.active, sort=EXCLUDED.sort`,
				strings.ToUpper(trimmed(c.Code)), trimmed(c.Name), c.IsIT, tag, active, i); err != nil {
				return err
			}
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "categories.replaced", EntityType: "category",
			Summary: fmt.Sprintf("%s replaced the category list (%d categories)", actor.Name, len(in)), Data: map[string]any{"count": len(in)}})
	})
	if err != nil {
		return nil, err
	}
	return a.ListCategories(ctx, false)
}

// ----- projects and trips -----

const projectCols = `p.id::text, p.kind, p.code, p.name, p.owner_id::text, p.department_id::text, p.site_id::text, p.budget_usd_minor,
 COALESCE(r.committed,0), COALESCE(r.approved,0), COALESCE(r.paid,0), COALESCE(r.pending,0), COALESCE(r.n,0), COALESCE(r.travellers,0),
 p.starts_on::text, p.ends_on::text, p.status`

// roll-up over the requests the viewer may see ($1 viewer, $2 now)
func projectRollup(vis string) string {
	return `LEFT JOIN LATERAL (
  SELECT count(*) FILTER (WHERE f.status NOT IN ('draft','rejected','withdrawn','cancelled','changes_requested')) AS n,
         count(DISTINCT f.requester_id) FILTER (WHERE f.status NOT IN ('draft','rejected','withdrawn','cancelled','changes_requested')) AS travellers,
         sum(f.total_usd_minor) FILTER (WHERE f.status IN ('submitted','in_review')) AS pending,
         sum(f.total_usd_minor) FILTER (WHERE f.status IN ('approved','revision_pending','invoiced','paid','closed')) AS approved,
         sum(f.paid_usd_minor) FILTER (WHERE f.status IN ('paid','closed')) AS paid,
         sum(f.total_usd_minor) FILTER (WHERE f.status IN ('submitted','in_review','approved','revision_pending','invoiced','paid','closed')) AS committed
  FROM request_facts f WHERE f.project_id = p.id AND ` + vis + `) r ON true`
}

func scanProject(row interface{ Scan(...any) error }) (Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.Kind, &p.Code, &p.Name, &p.OwnerID, &p.DepartmentID, &p.SiteID, &p.BudgetUSDMinor, &p.CommittedUSD, &p.ApprovedUSD, &p.PaidUSD, &p.PendingUSD,
		&p.RequestCount, &p.Travellers, &p.StartsOn, &p.EndsOn, &p.Status)
	return p, err
}

func (a *App) ListProjects(ctx context.Context, viewer User, kind string) ([]Project, error) {
	args := []any{viewer.ID, a.Clock.Now()}
	q := `SELECT ` + projectCols + ` FROM projects p ` + projectRollup(visibleSQL(viewerOf(viewer)))
	if kind == "project" || kind == "trip" {
		q += ` WHERE p.kind=$3`
		args = append(args, kind)
	}
	rows, err := a.Q(ctx).Query(ctx, q+` ORDER BY p.status, p.kind, p.name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type ProjectDetail struct {
	Project
	Requests   []RequestSummary `json:"requests"`
	ByCategory []SpendRow       `json:"by_category"`
}

// GetProject answers "what has the finance system cost us in total", within what the caller may see.
func (a *App) GetProject(ctx context.Context, viewer User, id string) (ProjectDetail, error) {
	if !validUUID(id) {
		return ProjectDetail{}, NotFound("project")
	}
	p, err := scanProject(a.Q(ctx).QueryRow(ctx, `SELECT `+projectCols+` FROM projects p `+projectRollup(visibleSQL(viewerOf(viewer)))+` WHERE p.id=$3::uuid`, viewer.ID, a.Clock.Now(), id))
	if isNoRows(err) {
		return ProjectDetail{}, NotFound("project")
	}
	if err != nil {
		return ProjectDetail{}, err
	}
	page, err := a.ListRequests(ctx, viewer, ListFilter{ProjectID: id, Limit: 200, ownRightOnly: true})
	if err != nil {
		return ProjectDetail{}, err
	}
	d := ProjectDetail{Project: p, Requests: page.Items, ByCategory: []SpendRow{}}
	rows, err := a.Q(ctx).Query(ctx, `
SELECT c.id::text, c.name, count(*), COALESCE(sum(f.total_usd_minor) FILTER (WHERE f.status IN ('submitted','in_review')),0),
  COALESCE(sum(f.total_usd_minor) FILTER (WHERE f.status IN ('approved','revision_pending','invoiced','paid','closed')),0),
  COALESCE(sum(f.paid_usd_minor) FILTER (WHERE f.status IN ('paid','closed')),0)
FROM request_facts f JOIN categories c ON c.id=f.category_id
WHERE f.project_id=$3::uuid AND f.status NOT IN ('draft','rejected','withdrawn','cancelled','changes_requested') AND `+visibleSQL(viewerOf(viewer))+` GROUP BY c.id, c.name ORDER BY 5 DESC`, viewer.ID, a.Clock.Now(), id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var r SpendRow
		if err := rows.Scan(&r.Key, &r.Label, &r.Count, &r.PendingUSD, &r.ApprovedUSD, &r.PaidUSD); err != nil {
			return d, err
		}
		r.CommittedUSD = r.PendingUSD + r.ApprovedUSD
		d.ByCategory = append(d.ByCategory, r)
	}
	return d, rows.Err()
}

type ProjectInput struct {
	Kind           string  `json:"kind"`
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	OwnerID        *string `json:"owner_id"`
	DepartmentID   *string `json:"department_id"`
	SiteID         *string `json:"site_id"`
	BudgetUSDMinor *int64  `json:"budget_usd_minor"`
	StartsOn       *string `json:"starts_on"`
	EndsOn         *string `json:"ends_on"`
	Status         *string `json:"status"`
}

func (a *App) CreateProject(ctx context.Context, actor User, in ProjectInput) (Project, error) {
	if !actor.Has("admin") && !actor.Has("finance") && !actor.Has("coo") && !actor.Has("dept_head") {
		return Project{}, Forbidden("Only heads of department, Finance, the COO or an administrator can add projects and trips")
	}
	in.Code, in.Name = strings.ToUpper(trimmed(in.Code)), trimmed(in.Name)
	if (in.Kind != "project" && in.Kind != "trip") || in.Code == "" || in.Name == "" {
		return Project{}, Invalid("A project or trip needs a kind, a code and a name")
	}
	var id string
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		owner := derefStr(in.OwnerID)
		if owner == "" {
			owner = actor.ID
		}
		starts, err := parseDate(in.StartsOn)
		if err != nil {
			return err
		}
		ends, err := parseDate(in.EndsOn)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO projects (kind, code, name, owner_id, department_id, site_id, budget_usd_minor, starts_on, ends_on)
VALUES ($1,$2,$3,$4::uuid,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid,$7,$8,$9) RETURNING id::text`, in.Kind, in.Code, in.Name, owner, derefStr(in.DepartmentID), derefStr(in.SiteID), in.BudgetUSDMinor, starts, ends).Scan(&id)
		if err != nil {
			if strings.Contains(err.Error(), "duplicate key") {
				return Invalid("That code is already used", FieldError{"code", "That code is already used"})
			}
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "project.created", EntityType: "project", EntityID: id,
			Summary: fmt.Sprintf("%s added the %s %s", actor.Name, in.Kind, in.Name), Data: map[string]any{"code": in.Code, "kind": in.Kind, "budget_usd_minor": in.BudgetUSDMinor}})
	})
	if err != nil {
		return Project{}, err
	}
	d, err := a.GetProject(ctx, actor, id)
	return d.Project, err
}

// ----- policy -----

type Policy struct {
	Version       int           `json:"version"`
	EffectiveFrom time.Time     `json:"effective_from"`
	CreatedBy     *string       `json:"created_by"`
	CreatedByName *string       `json:"created_by_name"`
	Note          string        `json:"note"`
	Config        policy.Config `json:"config"`
	Active        bool          `json:"active"`
}

func (a *App) ListPolicies(ctx context.Context) ([]Policy, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT p.version, p.effective_from, p.created_by::text, u.display_name, p.note, p.config FROM policies p LEFT JOIN users u ON u.id=p.created_by ORDER BY p.version DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Policy{}
	now := a.Clock.Now()
	activeSet := false
	for rows.Next() {
		var p Policy
		var raw []byte
		if err := rows.Scan(&p.Version, &p.EffectiveFrom, &p.CreatedBy, &p.CreatedByName, &p.Note, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &p.Config)
		if !activeSet && !p.EffectiveFrom.After(now) {
			p.Active, activeSet = true, true
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type PolicyInput struct {
	Config policy.Config `json:"config"`
	Note   string        `json:"note"`
}

// CreatePolicyVersion publishes a new version. Requests already submitted keep the version they were routed under.
func (a *App) CreatePolicyVersion(ctx context.Context, actor User, in PolicyInput) (Policy, error) {
	if !actor.Has("admin") {
		return Policy{}, Forbidden("Only an administrator can publish a policy version")
	}
	if err := a.notWhileCovering(ctx, actor, "the policy or its thresholds"); err != nil {
		return Policy{}, err
	}
	cfg := in.Config.Normalize()
	if probs := cfg.Validate(); len(probs) > 0 {
		return Policy{}, Invalid(probs[0])
	}
	if trimmed(in.Note) == "" {
		return Policy{}, Invalid("Say what changed and why", FieldError{"note", "Say what changed and why"})
	}
	var version int
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7002)`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(version),0)+1 FROM policies`).Scan(&version); err != nil {
			return err
		}
		raw, _ := json.Marshal(cfg)
		if _, err := tx.Exec(ctx, `INSERT INTO policies (version, effective_from, created_by, note, config) VALUES ($1,$2,$3,$4,$5::jsonb)`, version, a.Clock.Now(), actor.ID, trimmed(in.Note), string(raw)); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "policy.created", EntityType: "policy", Summary: fmt.Sprintf("%s published approval policy v%d: %s", actor.Name, version, trimmed(in.Note)),
			Data: map[string]any{"version": version, "coo_threshold_usd_minor": cfg.COOThresholdUSDMinor, "travel_threshold_usd_minor": cfg.TravelThresholdUSDMinor,
				"delegate_cap_usd_minor": cfg.DelegateCapUSDMinor, "note": trimmed(in.Note)}})
	})
	if err != nil {
		return Policy{}, err
	}
	all, err := a.ListPolicies(ctx)
	if err != nil {
		return Policy{}, err
	}
	for _, p := range all {
		if p.Version == version {
			return p, nil
		}
	}
	return Policy{}, NotFound("policy")
}

// ----- people -----

type UserDTO struct {
	ID             string   `json:"id"`
	Email          string   `json:"email"`
	DisplayName    string   `json:"display_name"`
	Title          string   `json:"title"`
	ManagerID      *string  `json:"manager_id"`
	DepartmentID   *string  `json:"department_id"`
	DepartmentName *string  `json:"department_name"`
	SiteID         *string  `json:"site_id"`
	SiteName       *string  `json:"site_name"`
	Roles          []string `json:"roles"`
	Active         bool     `json:"active"`
	Locale         string   `json:"locale"`
	Handle         string   `json:"handle"`
	ManagerName    *string  `json:"manager_name"`
}

func (a *App) ListUsers(ctx context.Context, q, role string, active *bool) ([]UserDTO, error) {
	args := []any{}
	where := []string{"true"}
	if t := trimmed(q); t != "" {
		args = append(args, "%"+likeEscape(strings.ToLower(t))+"%")
		where = append(where, fmt.Sprintf("(lower(u.display_name) LIKE $%d OR lower(u.email) LIKE $%d OR lower(u.title) LIKE $%d)", len(args), len(args), len(args)))
	}
	if role != "" {
		args = append(args, role)
		where = append(where, fmt.Sprintf("$%d = ANY(u.roles)", len(args)))
	}
	if active != nil {
		args = append(args, *active)
		where = append(where, fmt.Sprintf("u.active = $%d", len(args)))
	}
	rows, err := a.Q(ctx).Query(ctx, `
SELECT u.id::text, u.email, u.display_name, u.title, u.manager_id::text, u.department_id::text, d.name, u.site_id::text, s.name, u.roles, u.active, u.locale, m.display_name
FROM users u LEFT JOIN departments d ON d.id=u.department_id LEFT JOIN sites s ON s.id=u.site_id LEFT JOIN users m ON m.id=u.manager_id
WHERE `+strings.Join(where, " AND ")+` ORDER BY u.display_name LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserDTO{}
	for rows.Next() {
		var u UserDTO
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.Title, &u.ManagerID, &u.DepartmentID, &u.DepartmentName, &u.SiteID, &u.SiteName, &u.Roles, &u.Active, &u.Locale, &u.ManagerName); err != nil {
			return nil, err
		}
		u.Handle = u.Email[:strings.IndexByte(u.Email, '@')]
		out = append(out, u)
	}
	return out, rows.Err()
}

func (a *App) UserDTOByID(ctx context.Context, id string) (UserDTO, error) {
	list, err := a.ListUsers(ctx, "", "", nil)
	if err != nil {
		return UserDTO{}, err
	}
	for _, u := range list {
		if u.ID == id {
			return u, nil
		}
	}
	return UserDTO{}, NotFound("person")
}

type UserPatch struct {
	Roles        *[]string `json:"roles"`
	ManagerID    *string   `json:"manager_id"`
	DepartmentID *string   `json:"department_id"`
	SiteID       *string   `json:"site_id"`
	Active       *bool     `json:"active"`
	ClearManager bool      `json:"-"`
}

var validRoles = map[string]bool{"requester": true, "manager": true, "dept_head": true, "it_approver": true, "coo": true, "finance": true, "admin": true, "auditor": true}

func (a *App) UpdateUser(ctx context.Context, actor User, id string, patch UserPatch, raw map[string]json.RawMessage) (UserDTO, error) {
	if !actor.Has("admin") {
		return UserDTO{}, Forbidden("Only an administrator can change people")
	}
	if err := a.notWhileCovering(ctx, actor, "people or their roles"); err != nil {
		return UserDTO{}, err
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		u, err := a.UserByID(ctx, id)
		if err != nil {
			return err
		}
		changes := map[string]any{}
		if patch.Roles != nil {
			for _, r := range *patch.Roles {
				if !validRoles[r] {
					return Invalid("Unknown role " + r)
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE users SET roles=$2, updated_at=now() WHERE id=$1`, id, *patch.Roles); err != nil {
				return err
			}
			changes["roles"] = *patch.Roles
		}
		if _, set := raw["manager_id"]; set {
			var mid *string
			if patch.ManagerID != nil && *patch.ManagerID != "" {
				if *patch.ManagerID == id {
					return Invalid("Nobody can be their own manager")
				}
				snap, err := a.Snapshot(ctx)
				if err != nil {
					return err
				}
				for _, up := range snap.Chain(*patch.ManagerID) {
					if up == id {
						return Invalid("That would make a reporting loop")
					}
				}
				mid = patch.ManagerID
			}
			if _, err := tx.Exec(ctx, `UPDATE users SET manager_id=$2, updated_at=now() WHERE id=$1`, id, mid); err != nil {
				return err
			}
			changes["manager_id"] = derefStr(mid)
		}
		if patch.DepartmentID != nil {
			if _, err := tx.Exec(ctx, `UPDATE users SET department_id=NULLIF($2,'')::uuid, updated_at=now() WHERE id=$1`, id, *patch.DepartmentID); err != nil {
				return err
			}
			changes["department_id"] = *patch.DepartmentID
		}
		if patch.SiteID != nil {
			if _, err := tx.Exec(ctx, `UPDATE users SET site_id=NULLIF($2,'')::uuid, updated_at=now() WHERE id=$1`, id, *patch.SiteID); err != nil {
				return err
			}
			changes["site_id"] = *patch.SiteID
		}
		if patch.Active != nil {
			if _, err := tx.Exec(ctx, `UPDATE users SET active=$2, updated_at=now() WHERE id=$1`, id, *patch.Active); err != nil {
				return err
			}
			changes["active"] = *patch.Active
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "user.updated", EntityType: "user", EntityID: id,
			Summary: fmt.Sprintf("%s changed %s", actor.Name, u.Name), Data: changes})
	})
	if err != nil {
		return UserDTO{}, err
	}
	return a.UserDTOByID(ctx, id)
}
