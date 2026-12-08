package httpapi

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

func uuidString() string {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.NewString()
	}
	return id.String()
}

// ifMatch reads the request version from If-Match ("7", "\"7\"" or W/"7").
func ifMatch(c fiber.Ctx) (int, error) {
	v := strings.TrimSpace(c.Get("If-Match"))
	if v == "" {
		return 0, &app.Problem{Status: 428, Code: "precondition_required", Title: "Send If-Match", Detail: "Send the request version you were looking at in the If-Match header."}
	}
	v = strings.TrimPrefix(v, "W/")
	v = strings.Trim(v, `"`)
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, &app.Problem{Status: 400, Code: "bad_if_match", Title: "Bad If-Match", Detail: "If-Match is the request version, a whole number."}
	}
	return n, nil
}

func decode(c fiber.Ctx, v any) error {
	body := c.Body()
	if len(body) == 0 {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	if err := dec.Decode(v); err != nil {
		return &app.Problem{Status: 400, Code: "bad_json", Title: "That is not valid JSON", Detail: err.Error()}
	}
	return nil
}

func decodeRequired(c fiber.Ctx, v any) error {
	if len(c.Body()) == 0 {
		return &app.Problem{Status: 400, Code: "bad_json", Title: "A JSON body is required"}
	}
	return decode(c, v)
}

func etag(c fiber.Ctx, version int) {
	c.Set("ETag", `"`+strconv.Itoa(version)+`"`)
}

func sendDetail(c fiber.Ctx, d app.RequestDetail, status int) error {
	etag(c, d.Version)
	return c.Status(status).JSON(d)
}

func queryMulti(c fiber.Ctx, key string) []string {
	var out []string
	for _, v := range c.RequestCtx().QueryArgs().PeekMulti(key) {
		for _, p := range strings.Split(string(v), ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func queryInt(c fiber.Ctx, key string, def int) int {
	if v := c.Query(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func queryBoolPtr(c fiber.Ctx, key string) *bool {
	v := c.Query(key)
	if v == "" {
		return nil
	}
	b := v == "true" || v == "1"
	return &b
}
