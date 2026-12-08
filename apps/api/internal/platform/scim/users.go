package scim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

type userRow struct {
	ID, Email, DisplayName, Title, Locale string
	ExternalID, ManagerID, ManagerName    *string
	Dept, DeptID, Site                    *string
	Roles                                 []string
	Active                                bool
	Created, Updated                      time.Time
}

const userSelect = `
SELECT u.id::text, u.external_id, u.email, u.display_name, u.title, u.manager_id::text, m.display_name, d.name, d.id::text, s.code, u.roles, u.active, u.locale, u.created_at, u.updated_at
FROM users u LEFT JOIN users m ON m.id = u.manager_id LEFT JOIN departments d ON d.id = u.department_id LEFT JOIN sites s ON s.id = u.site_id`

func scanUser(row pgx.Row) (userRow, error) {
	var u userRow
	err := row.Scan(&u.ID, &u.ExternalID, &u.Email, &u.DisplayName, &u.Title, &u.ManagerID, &u.ManagerName, &u.Dept, &u.DeptID, &u.Site, &u.Roles, &u.Active, &u.Locale, &u.Created, &u.Updated)
	return u, err
}

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (s *Server) loadUser(ctx context.Context, q queryer, id string) (userRow, error) {
	if _, err := uuid.Parse(id); err != nil {
		return userRow{}, errNotFound("User", id)
	}
	u, err := scanUser(q.QueryRow(ctx, userSelect+` WHERE u.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return u, errNotFound("User", id)
	}
	return u, err
}

// resource renders a SCIM User resource.
func (s *Server) resource(u userRow) map[string]any {
	given, family := splitName(u.DisplayName)
	roles := make([]map[string]any, 0, len(u.Roles))
	for _, r := range u.Roles {
		roles = append(roles, map[string]any{"value": r})
	}
	schemas := []string{SchemaUser}
	out := map[string]any{
		"id": u.ID, "userName": u.Email, "displayName": u.DisplayName, "title": u.Title, "active": u.Active, "preferredLanguage": u.Locale,
		"name":   map[string]any{"formatted": u.DisplayName, "givenName": given, "familyName": family},
		"emails": []map[string]any{{"value": u.Email, "type": "work", "primary": true}},
		"roles":  roles,
		"meta":   map[string]any{"resourceType": "User", "created": u.Created.UTC().Format(time.RFC3339), "lastModified": u.Updated.UTC().Format(time.RFC3339), "location": s.loc("Users", u.ID)},
	}
	if u.ExternalID != nil {
		out["externalId"] = *u.ExternalID
	}
	if u.DeptID != nil {
		out["groups"] = []map[string]any{{"value": *u.DeptID, "display": deref(u.Dept), "$ref": s.loc("Groups", *u.DeptID), "type": "direct"}}
	}
	ent := map[string]any{}
	if u.Dept != nil {
		ent["department"] = *u.Dept
	}
	if u.ManagerID != nil {
		ent["manager"] = map[string]any{"value": *u.ManagerID, "$ref": s.loc("Users", *u.ManagerID), "displayName": deref(u.ManagerName)}
	}
	if len(ent) > 0 {
		out[SchemaEnterprise] = ent
		schemas = append(schemas, SchemaEnterprise)
	}
	if u.Site != nil {
		out[SchemaPreflight] = map[string]any{"site": *u.Site}
		schemas = append(schemas, SchemaPreflight)
	}
	out["schemas"] = schemas
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func splitName(display string) (given, family string) {
	parts := strings.Fields(display)
	switch len(parts) {
	case 0:
		return "", ""
	case 1:
		return parts[0], ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

// attrs is the set of attributes a request wants to write. nil = untouched.
type attrs struct {
	externalID, userName, email, displayName, given, family, title, locale *string
	active                                                                 *bool
	roles                                                                  *[]string
	manager                                                                *string // "" clears
	department, site                                                       *string // "" clears
}

type userBody struct {
	Schemas           []string        `json:"schemas"`
	ExternalID        *string         `json:"externalId"`
	UserName          *string         `json:"userName"`
	DisplayName       *string         `json:"displayName"`
	Title             *string         `json:"title"`
	PreferredLanguage *string         `json:"preferredLanguage"`
	Active            json.RawMessage `json:"active"`
	Name              *struct {
		Formatted  *string `json:"formatted"`
		GivenName  *string `json:"givenName"`
		FamilyName *string `json:"familyName"`
	} `json:"name"`
	Emails []struct {
		Value   string `json:"value"`
		Type    string `json:"type"`
		Primary *bool  `json:"primary"`
	} `json:"emails"`
	Roles []struct {
		Value string `json:"value"`
	} `json:"roles"`
	Enterprise *struct {
		Department *string `json:"department"`
		Manager    *struct {
			Value string `json:"value"`
		} `json:"manager"`
	} `json:"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"`
	Preflight *struct {
		Site *string `json:"site"`
	} `json:"urn:orvane:preflight:scim:1.0:User"`
}

func parseBool(raw json.RawMessage) (*bool, *scimError) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return &b, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true":
			b = true
			return &b, nil
		case "false":
			return &b, nil
		}
	}
	return nil, errBad("invalidValue", "active must be a boolean")
}

func (b userBody) toAttrs() (attrs, *scimError) {
	a := attrs{externalID: b.ExternalID, userName: b.UserName, displayName: b.DisplayName, title: b.Title, locale: b.PreferredLanguage}
	act, err := parseBool(b.Active)
	if err != nil {
		return a, err
	}
	a.active = act
	if b.Name != nil {
		a.given, a.family = b.Name.GivenName, b.Name.FamilyName
		if a.displayName == nil && b.Name.Formatted != nil {
			a.displayName = b.Name.Formatted
		}
	}
	for _, e := range b.Emails {
		if e.Primary != nil && *e.Primary || a.email == nil {
			v := e.Value
			a.email = &v
		}
	}
	if b.Roles != nil {
		rs := []string{}
		for _, r := range b.Roles {
			rs = append(rs, r.Value)
		}
		a.roles = &rs
	}
	if b.Enterprise != nil {
		a.department = b.Enterprise.Department
		if b.Enterprise.Manager != nil {
			v := b.Enterprise.Manager.Value
			a.manager = &v
		}
	}
	if b.Preflight != nil {
		a.site = b.Preflight.Site
	}
	return a, nil
}

func (a attrs) effectiveName(cur string) (string, bool) {
	if a.displayName != nil {
		return strings.TrimSpace(*a.displayName), true
	}
	if a.given != nil || a.family != nil {
		g, f := splitName(cur)
		if a.given != nil {
			g = *a.given
		}
		if a.family != nil {
			f = *a.family
		}
		return strings.TrimSpace(g + " " + f), true
	}
	return cur, false
}

func validateRoles(rs []string) *scimError {
	for _, r := range rs {
		if !knownRoles[r] {
			return errBad("invalidValue", "unknown role %q", r)
		}
	}
	return nil
}

var slugRe = regexp.MustCompile(`[^A-Z0-9]+`)

func (s *Server) resolveDept(ctx context.Context, tx pgx.Tx, name string) (string, *scimError, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM departments WHERE lower(name) = lower($1) OR lower(code) = lower($1) LIMIT 1`, name).Scan(&id)
	if err == nil {
		return id, nil, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, err
	}
	code := strings.Trim(slugRe.ReplaceAllString(strings.ToUpper(name), "_"), "_")
	if code == "" {
		return "", errBad("invalidValue", "department name is empty"), nil
	}
	err = tx.QueryRow(ctx, `INSERT INTO departments (code, name) VALUES ($1,$2) ON CONFLICT (code) DO UPDATE SET name = departments.name RETURNING id::text`, code, name).Scan(&id)
	return id, nil, err
}

func (s *Server) resolveSite(ctx context.Context, tx pgx.Tx, code string) (string, *scimError, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM sites WHERE lower(code) = lower($1) OR lower(name) = lower($1) LIMIT 1`, code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errBad("invalidValue", "unknown site %q", code), nil
	}
	return id, nil, err
}

func (s *Server) resolveManager(ctx context.Context, tx pgx.Tx, v string) (string, *scimError, error) {
	var id string
	var err error
	if _, perr := uuid.Parse(v); perr == nil {
		err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE id = $1 OR external_id = $2 LIMIT 1`, v, v).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE external_id = $1 OR lower(email) = lower($1) LIMIT 1`, v).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errBad("invalidValue", "manager %q does not exist", v), nil
	}
	return id, nil, err
}

type applyResult struct {
	user    userRow
	created bool
	changed []string
	left    bool // went from active to inactive: the leaver rule ran
	back    bool
	off     *offResultRef
}

type offResultRef struct{ handedSteps, handedReqs int }

// apply creates or updates a user from attrs. replace=true is PUT semantics for the optional attributes.
func (s *Server) apply(ctx context.Context, tx pgx.Tx, existing *userRow, a attrs, replace bool) (applyResult, error) {
	var res applyResult
	if a.roles != nil {
		if e := validateRoles(*a.roles); e != nil {
			return res, e
		}
	}
	email := ""
	if a.email != nil {
		email = strings.ToLower(strings.TrimSpace(*a.email))
	} else if a.userName != nil {
		email = strings.ToLower(strings.TrimSpace(*a.userName))
	}
	if existing == nil && !strings.Contains(email, "@") {
		return res, errBad("invalidValue", "userName must be the user's email address")
	}
	var deptID, siteID, mgrID *string
	if a.department != nil && *a.department != "" {
		id, se, err := s.resolveDept(ctx, tx, *a.department)
		if se != nil || err != nil {
			return res, firstErr(se, err)
		}
		deptID = &id
	}
	if a.site != nil && *a.site != "" {
		id, se, err := s.resolveSite(ctx, tx, *a.site)
		if se != nil || err != nil {
			return res, firstErr(se, err)
		}
		siteID = &id
	}
	if a.manager != nil && *a.manager != "" {
		id, se, err := s.resolveManager(ctx, tx, *a.manager)
		if se != nil || err != nil {
			return res, firstErr(se, err)
		}
		if existing != nil && id == existing.ID {
			return res, errBad("invalidValue", "a user cannot be their own manager")
		}
		mgrID = &id
	}

	if existing == nil {
		name, _ := a.effectiveName("")
		if name == "" {
			name = email
		}
		roles := []string{}
		if a.roles != nil {
			roles = *a.roles
		}
		active := true
		if a.active != nil {
			active = *a.active
		}
		locale := "en"
		if a.locale != nil && *a.locale != "" {
			locale = *a.locale
		}
		var id string
		err := tx.QueryRow(ctx, `
INSERT INTO users (external_id, email, display_name, title, manager_id, department_id, site_id, roles, active, locale)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id::text`,
			a.externalID, email, name, deref(a.title), mgrID, deptID, siteID, roles, active, locale).Scan(&id)
		if err != nil {
			if isUnique(err) {
				return res, &scimError{409, "uniqueness", "userName or externalId already exists"}
			}
			return res, err
		}
		if !active {
			if _, err := tx.Exec(ctx, `UPDATE users SET deprovisioned_at = $2 WHERE id = $1`, id, s.now()); err != nil {
				return res, err
			}
		}
		u, err := s.loadUser(ctx, tx, id)
		if err != nil {
			return res, err
		}
		res.user, res.created = u, true
		if err := s.auditEntry(ctx, tx, ports.AuditEntry{Summary: "Account provisioned by SCIM", Action: "user.provisioned", EntityType: "user", EntityID: id,
			Data: map[string]any{"external_id": deref(a.externalID), "email": email, "roles": roles, "source": "scim"}}); err != nil {
			return res, err
		}
		if err := s.event(ctx, tx, cloudevent.UserProvisioned, id, cloudevent.UserPayload{UserID: id, ExternalID: deref(a.externalID)}); err != nil {
			return res, err
		}
		return res, nil
	}

	// update
	sets := []string{}
	args := []any{existing.ID}
	add := func(col string, v any, name string) {
		args = append(args, v)
		sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)))
		res.changed = append(res.changed, name)
	}
	if a.externalID != nil && deref(existing.ExternalID) != *a.externalID {
		add("external_id", *a.externalID, "externalId")
	}
	if email != "" && email != strings.ToLower(existing.Email) {
		add("email", email, "userName")
	}
	if n, set := a.effectiveName(existing.DisplayName); set && n != "" && n != existing.DisplayName {
		add("display_name", n, "displayName")
	}
	if a.title != nil && *a.title != existing.Title {
		add("title", *a.title, "title")
	} else if replace && a.title == nil && existing.Title != "" {
		add("title", "", "title")
	}
	if a.locale != nil && *a.locale != "" && *a.locale != existing.Locale {
		add("locale", *a.locale, "preferredLanguage")
	}
	if a.roles != nil && !sameSet(*a.roles, existing.Roles) {
		add("roles", *a.roles, "roles")
	}
	switch {
	case a.manager != nil && mgrID != nil && deref(existing.ManagerID) != *mgrID:
		add("manager_id", *mgrID, "manager")
	case a.manager != nil && *a.manager == "" && existing.ManagerID != nil, replace && a.manager == nil && existing.ManagerID != nil:
		add("manager_id", nil, "manager")
	}
	switch {
	case deptID != nil && deref(existing.DeptID) != *deptID:
		add("department_id", *deptID, "department")
	case a.department != nil && *a.department == "" && existing.DeptID != nil, replace && a.department == nil && existing.DeptID != nil:
		add("department_id", nil, "department")
	}
	if siteID != nil {
		cur := ""
		_ = tx.QueryRow(ctx, `SELECT COALESCE(site_id::text,'') FROM users WHERE id=$1`, existing.ID).Scan(&cur)
		if cur != *siteID {
			add("site_id", *siteID, "site")
		}
	} else if a.site != nil && *a.site == "" {
		add("site_id", nil, "site")
	}
	if a.externalID != nil || len(sets) > 0 {
		sets = append(sets, "updated_at = now()")
	}
	if len(sets) > 0 {
		if _, err := tx.Exec(ctx, "UPDATE users SET "+strings.Join(sets, ", ")+" WHERE id = $1", args...); err != nil {
			if isUnique(err) {
				return res, &scimError{409, "uniqueness", "userName or externalId already exists"}
			}
			return res, err
		}
	}
	// active transitions
	if a.active != nil && *a.active != existing.Active {
		res.changed = append(res.changed, "active")
		if !*a.active {
			if s.Offboard == nil {
				return res, errors.New("offboarding is not configured")
			}
			off, err := s.Offboard.Deprovision(ctx, tx, existing.ID)
			if err != nil {
				if errors.Is(err, errNoSuccessor) {
					return res, &scimError{409, "mutability", err.Error()}
				}
				return res, err
			}
			res.left = true
			res.off = &offResultRef{handedSteps: len(off.HandedSteps), handedReqs: off.HandedReqs}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE users SET active = true, deprovisioned_at = NULL, updated_at = now() WHERE id = $1`, existing.ID); err != nil {
				return res, err
			}
			res.back = true
			if err := s.event(ctx, tx, cloudevent.UserProvisioned, existing.ID, cloudevent.UserPayload{UserID: existing.ID, ExternalID: deref(existing.ExternalID)}); err != nil {
				return res, err
			}
			if err := s.auditEntry(ctx, tx, ports.AuditEntry{Summary: "Account reactivated by SCIM", Action: "user.reactivated", EntityType: "user", EntityID: existing.ID, Data: map[string]any{"source": "scim"}}); err != nil {
				return res, err
			}
		}
	}
	u, err := s.loadUser(ctx, tx, existing.ID)
	if err != nil {
		return res, err
	}
	res.user = u
	if len(res.changed) > 0 && !res.left {
		if err := s.auditEntry(ctx, tx, ports.AuditEntry{Summary: "Account updated by SCIM", Action: "user.updated", EntityType: "user", EntityID: existing.ID, Data: map[string]any{"fields": res.changed, "source": "scim"}}); err != nil {
			return res, err
		}
	}
	return res, nil
}

var errNoSuccessor = offboardNoSuccessor()

func firstErr(a *scimError, b error) error {
	if a != nil {
		return a
	}
	return b
}

func isUnique(err error) bool { return err != nil && strings.Contains(err.Error(), "SQLSTATE 23505") }

func sameSet(a, b []string) bool {
	x, y := append([]string{}, a...), append([]string{}, b...)
	sort.Strings(x)
	sort.Strings(y)
	return strings.Join(x, ",") == strings.Join(y, ",")
}

func (s *Server) findExisting(ctx context.Context, tx pgx.Tx, externalID, email string) (*userRow, error) {
	if externalID != "" {
		u, err := scanUser(tx.QueryRow(ctx, userSelect+` WHERE u.external_id = $1`, externalID))
		if err == nil {
			return &u, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	if email != "" {
		u, err := scanUser(tx.QueryRow(ctx, userSelect+` WHERE lower(u.email) = lower($1)`, email))
		if err == nil {
			return &u, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	return nil, nil
}

func (s *Server) finish(ctx context.Context, res applyResult) {
	if res.left {
		if err := s.Offboard.RevokeSessions(ctx, res.user.ID); err != nil {
			s.logger().ErrorContext(ctx, "session revocation failed", "user_id", res.user.ID, "err", err.Error())
		}
	}
}

func (s *Server) createUser(c fiber.Ctx) error {
	var body userBody
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return s.fail(c, errBad("invalidSyntax", "invalid JSON"))
	}
	a, se := body.toAttrs()
	if se != nil {
		return s.fail(c, se)
	}
	if a.userName == nil && a.email == nil {
		return s.fail(c, errBad("invalidValue", "userName is required"))
	}
	ctx := c.Context()
	var res applyResult
	err := s.tx(ctx, func(tx pgx.Tx) error {
		email := strings.ToLower(deref(a.userName))
		if a.email != nil {
			email = strings.ToLower(*a.email)
		}
		existing, err := s.findExisting(ctx, tx, deref(a.externalID), email)
		if err != nil {
			return err
		}
		if existing != nil && existing.ExternalID != nil && a.externalID != nil && *existing.ExternalID != *a.externalID {
			return &scimError{409, "uniqueness", "userName belongs to a different externalId"}
		}
		res, err = s.apply(ctx, tx, existing, a, false)
		return err
	})
	if err != nil {
		s.logOp(ctx, "POST", "Users", deref(a.externalID), errResult(err), map[string]any{"userName": deref(a.userName)})
		return s.fail(c, err)
	}
	s.finish(ctx, res)
	result := "created"
	status := 201
	if !res.created {
		result, status = "upserted", 200 // upsert by externalId: the IdP re-sent a user we already hold
	}
	s.logOp(ctx, "POST", "Users", deref(res.user.ExternalID), result, map[string]any{"id": res.user.ID, "changed": res.changed})
	c.Set("Location", s.loc("Users", res.user.ID))
	return send(c, status, s.resource(res.user))
}

func errResult(err error) string {
	var se *scimError
	if errors.As(err, &se) {
		return fmt.Sprintf("error %d %s", se.Status, se.ScimType)
	}
	return "error 500"
}

func (s *Server) getUser(c fiber.Ctx) error {
	u, err := s.loadUser(c.Context(), s.Pool, c.Params("id"))
	if err != nil {
		return s.fail(c, err)
	}
	return send(c, 200, s.resource(u))
}

func (s *Server) listUsers(c fiber.Ctx) error {
	f, se := parseFilter(c.Query("filter"), "userName", "externalId", "id", "emails.value", "displayName")
	if se != nil {
		return s.fail(c, se)
	}
	start, _ := strconv.Atoi(c.Query("startIndex", "1"))
	if start < 1 {
		start = 1
	}
	count, err := strconv.Atoi(c.Query("count", "100"))
	if err != nil || count < 0 {
		count = 100
	}
	if count > 200 {
		count = 200
	}
	where, args := "", []any{}
	if f != nil {
		switch f.Attr {
		case "userName", "emails.value":
			where, args = " WHERE lower(u.email) = lower($1)", []any{f.Value}
		case "externalId":
			where, args = " WHERE u.external_id = $1", []any{f.Value}
		case "displayName":
			where, args = " WHERE lower(u.display_name) = lower($1)", []any{f.Value}
		case "id":
			if _, err := uuid.Parse(f.Value); err != nil {
				return send(c, 200, map[string]any{"schemas": []string{SchemaList}, "totalResults": 0, "itemsPerPage": 0, "startIndex": start, "Resources": []any{}})
			}
			where, args = " WHERE u.id = $1", []any{f.Value}
		}
	}
	ctx := c.Context()
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM users u`+where, args...).Scan(&total); err != nil {
		return s.fail(c, err)
	}
	res := []map[string]any{}
	if count > 0 {
		rows, err := s.Pool.Query(ctx, userSelect+where+fmt.Sprintf(" ORDER BY u.display_name, u.id LIMIT %d OFFSET %d", count, start-1), args...)
		if err != nil {
			return s.fail(c, err)
		}
		defer rows.Close()
		for rows.Next() {
			u, err := scanUser(rows)
			if err != nil {
				return s.fail(c, err)
			}
			res = append(res, s.resource(u))
		}
	}
	return send(c, 200, map[string]any{"schemas": []string{SchemaList}, "totalResults": total, "itemsPerPage": len(res), "startIndex": start, "Resources": res})
}

func (s *Server) replaceUser(c fiber.Ctx) error {
	var body userBody
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return s.fail(c, errBad("invalidSyntax", "invalid JSON"))
	}
	a, se := body.toAttrs()
	if se != nil {
		return s.fail(c, se)
	}
	ctx := c.Context()
	var res applyResult
	err := s.tx(ctx, func(tx pgx.Tx) error {
		cur, err := s.loadUser(ctx, tx, c.Params("id"))
		if err != nil {
			return err
		}
		res, err = s.apply(ctx, tx, &cur, a, true)
		return err
	})
	if err != nil {
		s.logOp(ctx, "PUT", "Users", deref(a.externalID), errResult(err), map[string]any{"id": c.Params("id")})
		return s.fail(c, err)
	}
	s.finish(ctx, res)
	s.logOp(ctx, "PUT", "Users", deref(res.user.ExternalID), "ok", map[string]any{"id": res.user.ID, "changed": res.changed})
	return send(c, 200, s.resource(res.user))
}

func (s *Server) deleteUser(c fiber.Ctx) error {
	ctx := c.Context()
	var res applyResult
	f := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		cur, err := s.loadUser(ctx, tx, c.Params("id"))
		if err != nil {
			return err
		}
		if !cur.Active {
			res.user = cur
			return nil
		}
		res, err = s.apply(ctx, tx, &cur, attrs{active: &f}, false)
		return err
	})
	if err != nil {
		s.logOp(ctx, "DELETE", "Users", "", errResult(err), map[string]any{"id": c.Params("id")})
		return s.fail(c, err)
	}
	s.finish(ctx, res)
	s.logOp(ctx, "DELETE", "Users", deref(res.user.ExternalID), "deprovisioned", map[string]any{"id": res.user.ID})
	return c.SendStatus(fiber.StatusNoContent) // accounts are never hard-deleted: the audit trail needs them
}
