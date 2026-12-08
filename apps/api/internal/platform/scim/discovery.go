package scim

import "github.com/gofiber/fiber/v3"

func (s *Server) serviceProviderConfig(c fiber.Ctx) error {
	return send(c, 200, map[string]any{
		"schemas":          []string{"urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"},
		"documentationUri": "https://preflight.atrix.dev/docs/operations/scim",
		"patch":            map[string]any{"supported": true},
		"bulk":             map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":           map[string]any{"supported": true, "maxResults": 200},
		"changePassword":   map[string]any{"supported": false},
		"sort":             map[string]any{"supported": false},
		"etag":             map[string]any{"supported": false},
		"authenticationSchemes": []map[string]any{{
			"type": "oauthbearertoken", "name": "Bearer token", "description": "Static bearer token issued to the identity provider",
			"specUri": "https://www.rfc-editor.org/rfc/rfc6750", "primary": true,
		}},
		"meta": map[string]any{"resourceType": "ServiceProviderConfig", "location": s.BaseURL + "/ServiceProviderConfig"},
	})
}

func attr(name, typ string, multi bool, mut string, extra map[string]any) map[string]any {
	a := map[string]any{"name": name, "type": typ, "multiValued": multi, "required": false, "caseExact": false, "mutability": mut, "returned": "default", "uniqueness": "none"}
	for k, v := range extra {
		a[k] = v
	}
	return a
}

func (s *Server) schemaList() []map[string]any {
	user := map[string]any{
		"id": SchemaUser, "name": "User", "description": "User Account",
		"attributes": []map[string]any{
			attr("userName", "string", false, "readWrite", map[string]any{"required": true, "uniqueness": "server"}),
			attr("externalId", "string", false, "readWrite", map[string]any{"caseExact": true}),
			attr("displayName", "string", false, "readWrite", nil),
			attr("title", "string", false, "readWrite", nil),
			attr("preferredLanguage", "string", false, "readWrite", nil),
			attr("active", "boolean", false, "readWrite", nil),
			attr("name", "complex", false, "readWrite", map[string]any{"subAttributes": []map[string]any{
				attr("formatted", "string", false, "readWrite", nil), attr("givenName", "string", false, "readWrite", nil), attr("familyName", "string", false, "readWrite", nil)}}),
			attr("emails", "complex", true, "readWrite", map[string]any{"subAttributes": []map[string]any{
				attr("value", "string", false, "readWrite", nil), attr("type", "string", false, "readWrite", nil), attr("primary", "boolean", false, "readWrite", nil)}}),
			attr("roles", "complex", true, "readWrite", map[string]any{"subAttributes": []map[string]any{attr("value", "string", false, "readWrite", nil)}}),
			attr("groups", "complex", true, "readOnly", map[string]any{"subAttributes": []map[string]any{attr("value", "string", false, "readOnly", nil), attr("display", "string", false, "readOnly", nil)}}),
		},
		"meta": map[string]any{"resourceType": "Schema", "location": s.BaseURL + "/Schemas/" + SchemaUser},
	}
	ent := map[string]any{
		"id": SchemaEnterprise, "name": "EnterpriseUser", "description": "Enterprise User",
		"attributes": []map[string]any{
			attr("department", "string", false, "readWrite", nil),
			attr("manager", "complex", false, "readWrite", map[string]any{"subAttributes": []map[string]any{
				attr("value", "string", false, "readWrite", nil), attr("$ref", "reference", false, "readWrite", nil), attr("displayName", "string", false, "readOnly", nil)}}),
		},
		"meta": map[string]any{"resourceType": "Schema", "location": s.BaseURL + "/Schemas/" + SchemaEnterprise},
	}
	pf := map[string]any{
		"id": SchemaPreflight, "name": "PreflightUser", "description": "Preflight site assignment",
		"attributes": []map[string]any{attr("site", "string", false, "readWrite", nil)},
		"meta":       map[string]any{"resourceType": "Schema", "location": s.BaseURL + "/Schemas/" + SchemaPreflight},
	}
	group := map[string]any{
		"id": SchemaGroup, "name": "Group", "description": "Group (a department)",
		"attributes": []map[string]any{
			attr("displayName", "string", false, "readWrite", map[string]any{"required": true}),
			attr("members", "complex", true, "readWrite", map[string]any{"subAttributes": []map[string]any{
				attr("value", "string", false, "immutable", nil), attr("display", "string", false, "readOnly", nil)}}),
		},
		"meta": map[string]any{"resourceType": "Schema", "location": s.BaseURL + "/Schemas/" + SchemaGroup},
	}
	return []map[string]any{user, ent, pf, group}
}

func (s *Server) schemas(c fiber.Ctx) error {
	list := s.schemaList()
	return send(c, 200, map[string]any{"schemas": []string{SchemaList}, "totalResults": len(list), "itemsPerPage": len(list), "startIndex": 1, "Resources": list})
}

func (s *Server) schemaByID(c fiber.Ctx) error {
	for _, sc := range s.schemaList() {
		if sc["id"] == c.Params("id") {
			return send(c, 200, sc)
		}
	}
	return s.fail(c, errNotFound("Schema", c.Params("id")))
}

func (s *Server) resourceTypeList() []map[string]any {
	return []map[string]any{
		{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:ResourceType"}, "id": "User", "name": "User", "endpoint": "/Users", "description": "User Account",
			"schema": SchemaUser, "schemaExtensions": []map[string]any{{"schema": SchemaEnterprise, "required": false}, {"schema": SchemaPreflight, "required": false}},
			"meta": map[string]any{"resourceType": "ResourceType", "location": s.BaseURL + "/ResourceTypes/User"}},
		{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:ResourceType"}, "id": "Group", "name": "Group", "endpoint": "/Groups", "description": "Group (department)",
			"schema": SchemaGroup, "meta": map[string]any{"resourceType": "ResourceType", "location": s.BaseURL + "/ResourceTypes/Group"}},
	}
}

func (s *Server) resourceTypes(c fiber.Ctx) error {
	list := s.resourceTypeList()
	return send(c, 200, map[string]any{"schemas": []string{SchemaList}, "totalResults": len(list), "itemsPerPage": len(list), "startIndex": 1, "Resources": list})
}

func (s *Server) resourceTypeByID(c fiber.Ctx) error {
	for _, rt := range s.resourceTypeList() {
		if rt["id"] == c.Params("id") {
			return send(c, 200, rt)
		}
	}
	return s.fail(c, errNotFound("ResourceType", c.Params("id")))
}
