package scim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

// Groups are departments: displayName is the department name, externalId its code, members its people.
type groupRow struct {
	ID, Code, Name string
	Members        []member
}

type member struct{ ID, Name string }

func (s *Server) loadGroup(ctx context.Context, q queryer, id string) (groupRow, error) {
	var g groupRow
	if _, err := uuid.Parse(id); err != nil {
		return g, errNotFound("Group", id)
	}
	err := q.QueryRow(ctx, `SELECT id::text, code, name FROM departments WHERE id = $1`, id).Scan(&g.ID, &g.Code, &g.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, errNotFound("Group", id)
	}
	if err != nil {
		return g, err
	}
	rows, err := q.Query(ctx, `SELECT id::text, display_name FROM users WHERE department_id = $1 AND active ORDER BY display_name`, id)
	if err != nil {
		return g, err
	}
	defer rows.Close()
	for rows.Next() {
		var m member
		if err := rows.Scan(&m.ID, &m.Name); err != nil {
			return g, err
		}
		g.Members = append(g.Members, m)
	}
	return g, rows.Err()
}

func (s *Server) groupResource(g groupRow) map[string]any {
	members := make([]map[string]any, 0, len(g.Members))
	for _, m := range g.Members {
		members = append(members, map[string]any{"value": m.ID, "display": m.Name, "$ref": s.loc("Users", m.ID), "type": "User"})
	}
	return map[string]any{
		"schemas": []string{SchemaGroup}, "id": g.ID, "externalId": g.Code, "displayName": g.Name, "members": members,
		"meta": map[string]any{"resourceType": "Group", "location": s.loc("Groups", g.ID), "created": time.Time{}.Format(time.RFC3339)},
	}
}

type groupBody struct {
	ExternalID  *string `json:"externalId"`
	DisplayName *string `json:"displayName"`
	Members     *[]struct {
		Value string `json:"value"`
	} `json:"members"`
}

func (s *Server) setMembers(ctx context.Context, tx pgx.Tx, groupID string, ids []string, replaceAll bool) error {
	if replaceAll {
		if _, err := tx.Exec(ctx, `UPDATE users SET department_id = NULL, updated_at = now() WHERE department_id = $1 AND NOT (id::text = ANY($2))`, groupID, ids); err != nil {
			return err
		}
	}
	for _, id := range ids {
		tag, err := tx.Exec(ctx, `UPDATE users SET department_id = $1, updated_at = now() WHERE id = $2 AND department_id IS DISTINCT FROM $1`, groupID, id)
		if err != nil {
			return err
		}
		_ = tag
	}
	return nil
}

func (s *Server) checkMembers(ctx context.Context, tx pgx.Tx, ids []string) *scimError {
	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil {
			return errBad("invalidValue", "member %q is not a user id", id)
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, id).Scan(&ok); err != nil || !ok {
			return errBad("invalidValue", "member %q does not exist", id)
		}
	}
	return nil
}

func (s *Server) createGroup(c fiber.Ctx) error {
	var b groupBody
	if err := json.Unmarshal(c.Body(), &b); err != nil || b.DisplayName == nil || strings.TrimSpace(*b.DisplayName) == "" {
		return s.fail(c, errBad("invalidValue", "displayName is required"))
	}
	ctx := c.Context()
	var g groupRow
	var created bool
	err := s.tx(ctx, func(tx pgx.Tx) error {
		name := strings.TrimSpace(*b.DisplayName)
		code := deref(b.ExternalID)
		if code == "" {
			code = strings.Trim(slugRe.ReplaceAllString(strings.ToUpper(name), "_"), "_")
		}
		var id string
		err := tx.QueryRow(ctx, `SELECT id::text FROM departments WHERE code = $1 OR lower(name) = lower($2)`, code, name).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			if err := tx.QueryRow(ctx, `INSERT INTO departments (code, name) VALUES ($1,$2) RETURNING id::text`, code, name).Scan(&id); err != nil {
				return err
			}
			created = true
		} else if err != nil {
			return err
		}
		if b.Members != nil {
			ids := make([]string, 0, len(*b.Members))
			for _, m := range *b.Members {
				ids = append(ids, m.Value)
			}
			if se := s.checkMembers(ctx, tx, ids); se != nil {
				return se
			}
			if err := s.setMembers(ctx, tx, id, ids, false); err != nil {
				return err
			}
		}
		if err := s.auditEntry(ctx, tx, ports.AuditEntry{Action: "group.upserted", EntityType: "department", EntityID: id, Data: map[string]any{"name": name, "source": "scim"}}); err != nil {
			return err
		}
		g, err = s.loadGroup(ctx, tx, id)
		return err
	})
	if err != nil {
		s.logOp(ctx, "POST", "Groups", deref(b.ExternalID), errResult(err), nil)
		return s.fail(c, err)
	}
	status, result := 200, "upserted"
	if created {
		status, result = 201, "created"
	}
	s.logOp(ctx, "POST", "Groups", g.Code, result, map[string]any{"id": g.ID})
	c.Set("Location", s.loc("Groups", g.ID))
	return send(c, status, s.groupResource(g))
}

func (s *Server) getGroup(c fiber.Ctx) error {
	g, err := s.loadGroup(c.Context(), s.Pool, c.Params("id"))
	if err != nil {
		return s.fail(c, err)
	}
	return send(c, 200, s.groupResource(g))
}

func (s *Server) listGroups(c fiber.Ctx) error {
	f, se := parseFilter(c.Query("filter"), "displayName", "externalId", "id")
	if se != nil {
		return s.fail(c, se)
	}
	where, args := "", []any{}
	if f != nil {
		switch f.Attr {
		case "displayName":
			where, args = " WHERE lower(name) = lower($1)", []any{f.Value}
		case "externalId":
			where, args = " WHERE code = $1", []any{f.Value}
		case "id":
			if _, err := uuid.Parse(f.Value); err != nil {
				return send(c, 200, map[string]any{"schemas": []string{SchemaList}, "totalResults": 0, "itemsPerPage": 0, "startIndex": 1, "Resources": []any{}})
			}
			where, args = " WHERE id = $1", []any{f.Value}
		}
	}
	start, _ := strconv.Atoi(c.Query("startIndex", "1"))
	if start < 1 {
		start = 1
	}
	count, err := strconv.Atoi(c.Query("count", "100"))
	if err != nil || count < 0 || count > 200 {
		count = 100
	}
	ctx := c.Context()
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM departments`+where, args...).Scan(&total); err != nil {
		return s.fail(c, err)
	}
	rows, err := s.Pool.Query(ctx, `SELECT id::text FROM departments`+where+fmt.Sprintf(" ORDER BY name LIMIT %d OFFSET %d", count, start-1), args...)
	if err != nil {
		return s.fail(c, err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return s.fail(c, err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	out := []map[string]any{}
	for _, id := range ids {
		g, err := s.loadGroup(ctx, s.Pool, id)
		if err != nil {
			return s.fail(c, err)
		}
		out = append(out, s.groupResource(g))
	}
	return send(c, 200, map[string]any{"schemas": []string{SchemaList}, "totalResults": total, "itemsPerPage": len(out), "startIndex": start, "Resources": out})
}

func (s *Server) replaceGroup(c fiber.Ctx) error {
	var b groupBody
	if err := json.Unmarshal(c.Body(), &b); err != nil {
		return s.fail(c, errBad("invalidSyntax", "invalid JSON"))
	}
	ctx := c.Context()
	var g groupRow
	err := s.tx(ctx, func(tx pgx.Tx) error {
		cur, err := s.loadGroup(ctx, tx, c.Params("id"))
		if err != nil {
			return err
		}
		if b.DisplayName != nil && strings.TrimSpace(*b.DisplayName) != "" && *b.DisplayName != cur.Name {
			if _, err := tx.Exec(ctx, `UPDATE departments SET name = $2 WHERE id = $1`, cur.ID, strings.TrimSpace(*b.DisplayName)); err != nil {
				return err
			}
		}
		if b.Members != nil {
			ids := []string{}
			for _, m := range *b.Members {
				ids = append(ids, m.Value)
			}
			if se := s.checkMembers(ctx, tx, ids); se != nil {
				return se
			}
			if err := s.setMembers(ctx, tx, cur.ID, ids, true); err != nil {
				return err
			}
		}
		if err := s.auditEntry(ctx, tx, ports.AuditEntry{Action: "group.updated", EntityType: "department", EntityID: cur.ID, Data: map[string]any{"source": "scim"}}); err != nil {
			return err
		}
		g, err = s.loadGroup(ctx, tx, cur.ID)
		return err
	})
	if err != nil {
		return s.fail(c, err)
	}
	s.logOp(ctx, "PUT", "Groups", g.Code, "ok", map[string]any{"id": g.ID})
	return send(c, 200, s.groupResource(g))
}

func (s *Server) patchGroup(c fiber.Ctx) error {
	var body patchBody
	if err := json.Unmarshal(c.Body(), &body); err != nil || len(body.Operations) == 0 {
		return s.fail(c, errBad("invalidSyntax", "Operations is required"))
	}
	ctx := c.Context()
	var g groupRow
	err := s.tx(ctx, func(tx pgx.Tx) error {
		cur, err := s.loadGroup(ctx, tx, c.Params("id"))
		if err != nil {
			return err
		}
		for _, op := range body.Operations {
			o := strings.ToLower(op.Op)
			path := strings.TrimSpace(op.Path)
			lp := strings.ToLower(path)
			switch {
			case lp == "displayname", lp == "" && o != "remove" && isObject(op.Value, "displayName"):
				var name string
				if lp == "" {
					var obj struct {
						DisplayName string `json:"displayName"`
					}
					_ = json.Unmarshal(op.Value, &obj)
					name = obj.DisplayName
				} else if v, ok := strVal(op.Value); ok {
					name = v
				}
				if strings.TrimSpace(name) == "" {
					return errBad("invalidValue", "displayName cannot be empty")
				}
				if _, err := tx.Exec(ctx, `UPDATE departments SET name = $2 WHERE id = $1`, cur.ID, name); err != nil {
					return err
				}
			case strings.HasPrefix(lp, "members"):
				ids, se := memberIDs(path, op.Value)
				if se != nil {
					return se
				}
				if se := s.checkMembersForOp(ctx, tx, o, ids); se != nil {
					return se
				}
				switch o {
				case "add":
					err = s.setMembers(ctx, tx, cur.ID, ids, false)
				case "replace":
					err = s.setMembers(ctx, tx, cur.ID, ids, true)
				case "remove":
					if len(ids) == 0 {
						_, err = tx.Exec(ctx, `UPDATE users SET department_id = NULL WHERE department_id = $1`, cur.ID)
					} else {
						_, err = tx.Exec(ctx, `UPDATE users SET department_id = NULL, updated_at = now() WHERE department_id = $1 AND id::text = ANY($2)`, cur.ID, ids)
					}
				default:
					return errBad("invalidSyntax", "unknown op %q", op.Op)
				}
				if err != nil {
					return err
				}
			default:
				return errBad("invalidPath", "unsupported group path %q", path)
			}
		}
		if err := s.auditEntry(ctx, tx, ports.AuditEntry{Action: "group.updated", EntityType: "department", EntityID: cur.ID, Data: map[string]any{"source": "scim", "ops": len(body.Operations)}}); err != nil {
			return err
		}
		g, err = s.loadGroup(ctx, tx, cur.ID)
		return err
	})
	if err != nil {
		s.logOp(ctx, "PATCH", "Groups", "", errResult(err), map[string]any{"id": c.Params("id")})
		return s.fail(c, err)
	}
	s.logOp(ctx, "PATCH", "Groups", g.Code, "ok", map[string]any{"id": g.ID})
	return send(c, 200, s.groupResource(g))
}

func (s *Server) checkMembersForOp(ctx context.Context, tx pgx.Tx, op string, ids []string) *scimError {
	if op == "remove" {
		return nil
	}
	return s.checkMembers(ctx, tx, ids)
}

func isObject(raw json.RawMessage, key string) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	_, ok := m[key]
	return ok
}

// memberIDs reads `members`, `members[value eq "id"]` or an object holding members.
func memberIDs(path string, raw json.RawMessage) ([]string, *scimError) {
	if m := filterPathRe.FindStringSubmatch(path); m != nil && strings.EqualFold(m[1], "members") && strings.EqualFold(m[2], "value") {
		return []string{strings.Trim(m[3], `"`)}, nil
	}
	var arr []struct {
		Value string `json:"value"`
	}
	if json.Unmarshal(raw, &arr) == nil {
		out := make([]string, 0, len(arr))
		for _, a := range arr {
			out = append(out, a.Value)
		}
		return out, nil
	}
	var obj struct {
		Members []struct {
			Value string `json:"value"`
		} `json:"members"`
	}
	if json.Unmarshal(raw, &obj) == nil && obj.Members != nil {
		out := make([]string, 0, len(obj.Members))
		for _, a := range obj.Members {
			out = append(out, a.Value)
		}
		return out, nil
	}
	if strings.EqualFold(strings.TrimSpace(path), "members") && len(raw) == 0 {
		return nil, nil
	}
	return nil, errBad("invalidValue", "members must be a list of {value}")
}

func (s *Server) deleteGroup(c fiber.Ctx) error {
	ctx := c.Context()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		g, err := s.loadGroup(ctx, tx, c.Params("id"))
		if err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM requests WHERE department_id = $1) OR EXISTS (SELECT 1 FROM projects WHERE department_id = $1)`, g.ID).Scan(&used); err != nil {
			return err
		}
		if used {
			return &scimError{409, "mutability", "group is referenced by requests or projects and cannot be deleted"}
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET department_id = NULL WHERE department_id = $1`, g.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM departments WHERE id = $1`, g.ID); err != nil {
			return err
		}
		return s.auditEntry(ctx, tx, ports.AuditEntry{Action: "group.deleted", EntityType: "department", EntityID: g.ID, Data: map[string]any{"name": g.Name, "source": "scim"}})
	})
	if err != nil {
		return s.fail(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
