package scim

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/offboard"
)

func offboardNoSuccessor() error { return offboard.ErrNoSuccessor }

type patchOp struct {
	Op    string          `json:"op"`
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value"`
}

type patchBody struct {
	Schemas    []string  `json:"schemas"`
	Operations []patchOp `json:"Operations"`
}

var (
	filterPathRe = regexp.MustCompile(`^(\w+)\[\s*(\w+)\s+eq\s+("(?:[^"\\]|\\.)*"|true|false)\s*\](?:\.(\w+))?$`)
	subAttrRe    = regexp.MustCompile(`(?i)^(name|manager|emails)\.(\w+)$`)
)

// normalizePath maps every spelling a client may use to one canonical attribute key.
func normalizePath(p string) (key, filterAttr, filterVal string, se *scimError) {
	p = strings.TrimSpace(p)
	for _, prefix := range []string{SchemaEnterprise + ":", SchemaPreflight + ":", SchemaUser + ":"} {
		if len(p) > len(prefix) && strings.EqualFold(p[:len(prefix)], prefix) {
			p = p[len(prefix):]
		}
	}
	if m := filterPathRe.FindStringSubmatch(p); m != nil {
		fv := strings.Trim(m[3], `"`)
		switch strings.ToLower(m[1]) {
		case "emails":
			if m[4] == "" || strings.EqualFold(m[4], "value") {
				return "email", strings.ToLower(m[2]), fv, nil
			}
		case "roles":
			return "roles", strings.ToLower(m[2]), fv, nil
		}
		return "", "", "", errBad("invalidPath", "unsupported path %q", p)
	}
	switch strings.ToLower(p) {
	case "active":
		return "active", "", "", nil
	case "username":
		return "userName", "", "", nil
	case "externalid":
		return "externalId", "", "", nil
	case "displayname", "name.formatted":
		return "displayName", "", "", nil
	case "name.givenname":
		return "given", "", "", nil
	case "name.familyname":
		return "family", "", "", nil
	case "title":
		return "title", "", "", nil
	case "preferredlanguage", "locale":
		return "locale", "", "", nil
	case "emails", "emails.value":
		return "email", "", "", nil
	case "roles":
		return "roles", "", "", nil
	case "manager", "manager.value":
		return "manager", "", "", nil
	case "department":
		return "department", "", "", nil
	case "site":
		return "site", "", "", nil
	}
	if m := subAttrRe.FindStringSubmatch(p); m != nil {
		return normalizePath(strings.ToLower(m[1]) + "." + strings.ToLower(m[2]))
	}
	return "", "", "", errBad("invalidPath", "unsupported path %q", p)
}

func strVal(raw json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s, true
	}
	return "", false
}

// patchState tracks the working role list so add/remove against the current set are exact.
type patchState struct {
	a            attrs
	roles        []string
	touchedRoles bool
}

func (ps *patchState) setRoles(r []string) {
	ps.roles = r
	ps.touchedRoles = true
	cp := append([]string{}, r...)
	ps.a.roles = &cp
}

// applyOne applies one operation. It is exported to the tests through applyPatch.
func (ps *patchState) applyOne(op, path string, raw json.RawMessage) *scimError {
	op = strings.ToLower(op)
	if op != "add" && op != "replace" && op != "remove" {
		return errBad("invalidSyntax", "unknown op %q", op)
	}
	if path == "" {
		if op == "remove" {
			return errBad("noTarget", "remove requires a path")
		}
		return ps.applyObject(op, raw)
	}
	key, fAttr, fVal, se := normalizePath(path)
	if se != nil {
		return se
	}
	if op == "remove" {
		return ps.remove(key, fAttr, fVal)
	}
	return ps.set(op, key, fAttr, fVal, raw)
}

func (ps *patchState) applyObject(op string, raw json.RawMessage) *scimError {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return errBad("invalidSyntax", "a patch without path needs an object value")
	}
	for k, v := range obj {
		lk := strings.ToLower(k)
		switch {
		case lk == strings.ToLower(SchemaEnterprise), lk == strings.ToLower(SchemaPreflight):
			var sub map[string]json.RawMessage
			if err := json.Unmarshal(v, &sub); err != nil {
				return errBad("invalidSyntax", "extension value must be an object")
			}
			for sk, sv := range sub {
				if se := ps.applyOne(op, sk, sv); se != nil {
					return se
				}
			}
		case lk == "name":
			var sub map[string]json.RawMessage
			if err := json.Unmarshal(v, &sub); err != nil {
				return errBad("invalidSyntax", "name must be an object")
			}
			for sk, sv := range sub {
				if se := ps.applyOne(op, "name."+sk, sv); se != nil {
					return se
				}
			}
		default:
			if se := ps.applyOne(op, k, v); se != nil {
				return se
			}
		}
	}
	return nil
}

func (ps *patchState) set(op, key, fAttr, fVal string, raw json.RawMessage) *scimError {
	str := func() (string, *scimError) {
		if s, ok := strVal(raw); ok {
			return s, nil
		}
		// complex values such as {"value": "..."} (manager) or [{"value": "..."}] (emails)
		var o struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(raw, &o) == nil && o.Value != "" {
			return o.Value, nil
		}
		var arr []struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 {
			return arr[0].Value, nil
		}
		return "", errBad("invalidValue", "expected a string value for %s", key)
	}
	switch key {
	case "active":
		b, se := parseBool(raw)
		if se != nil || b == nil {
			return errBad("invalidValue", "active must be a boolean")
		}
		ps.a.active = b
	case "userName", "externalId", "displayName", "given", "family", "title", "locale", "email", "department", "site", "manager":
		v, se := str()
		if se != nil {
			return se
		}
		p := &v
		switch key {
		case "userName":
			ps.a.userName = p
		case "externalId":
			ps.a.externalID = p
		case "displayName":
			ps.a.displayName = p
		case "given":
			ps.a.given = p
		case "family":
			ps.a.family = p
		case "title":
			ps.a.title = p
		case "locale":
			ps.a.locale = p
		case "email":
			ps.a.email = p
		case "department":
			ps.a.department = p
		case "site":
			ps.a.site = p
		case "manager":
			ps.a.manager = p
		}
	case "roles":
		var vals []string
		var arr []struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(raw, &arr) == nil {
			for _, r := range arr {
				vals = append(vals, r.Value)
			}
		} else if s, ok := strVal(raw); ok {
			vals = []string{s}
		} else {
			return errBad("invalidValue", "roles must be a list of {value}")
		}
		if op == "replace" {
			ps.setRoles(vals)
		} else {
			cur := append([]string{}, ps.roles...)
			for _, v := range vals {
				if !contains(cur, v) {
					cur = append(cur, v)
				}
			}
			ps.setRoles(cur)
		}
	}
	return nil
}

func (ps *patchState) remove(key, fAttr, fVal string) *scimError {
	switch key {
	case "roles":
		if fAttr == "value" {
			var out []string
			for _, r := range ps.roles {
				if r != fVal {
					out = append(out, r)
				}
			}
			ps.setRoles(append([]string{}, out...))
		} else {
			ps.setRoles([]string{})
		}
	case "manager":
		e := ""
		ps.a.manager = &e
	case "department":
		e := ""
		ps.a.department = &e
	case "site":
		e := ""
		ps.a.site = &e
	case "title":
		e := ""
		ps.a.title = &e
	case "displayName", "userName", "externalId", "email", "active", "given", "family", "locale":
		return &scimError{400, "mutability", "attribute " + key + " cannot be removed"}
	}
	return nil
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Server) patchUser(c fiber.Ctx) error {
	var body patchBody
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return s.fail(c, errBad("invalidSyntax", "invalid JSON"))
	}
	if len(body.Operations) == 0 {
		return s.fail(c, errBad("invalidSyntax", "Operations is required"))
	}
	ctx := c.Context()
	var res applyResult
	err := s.tx(ctx, func(tx pgx.Tx) error {
		cur, err := s.loadUser(ctx, tx, c.Params("id"))
		if err != nil {
			return err
		}
		ps := &patchState{roles: append([]string{}, cur.Roles...)}
		for _, op := range body.Operations {
			if se := ps.applyOne(op.Op, op.Path, op.Value); se != nil {
				return se
			}
		}
		res, err = s.apply(ctx, tx, &cur, ps.a, false)
		return err
	})
	if err != nil {
		s.logOp(ctx, "PATCH", "Users", "", errResult(err), map[string]any{"id": c.Params("id")})
		return s.fail(c, err)
	}
	s.finish(ctx, res)
	result := "ok"
	if res.left {
		result = "deprovisioned"
	}
	s.logOp(ctx, "PATCH", "Users", deref(res.user.ExternalID), result, map[string]any{"id": res.user.ID, "changed": res.changed})
	return send(c, 200, s.resource(res.user))
}
