package scim

import (
	"regexp"
	"strings"
)

// Filter is the supported subset of RFC 7644 section 3.4.2.2: a single `attr eq "value"`.
type Filter struct{ Attr, Value string }

var filterRe = regexp.MustCompile(`^\s*([A-Za-z][A-Za-z0-9_.:\-]*)\s+[eE][qQ]\s+"((?:[^"\\]|\\.)*)"\s*$`)

func parseFilter(raw string, allowed ...string) (*Filter, *scimError) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	m := filterRe.FindStringSubmatch(raw)
	if m == nil {
		return nil, errBad("invalidFilter", "unsupported filter %q: only `attr eq \"value\"` is supported", raw)
	}
	attr := m[1]
	for _, a := range allowed {
		if strings.EqualFold(a, attr) {
			return &Filter{Attr: a, Value: strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(m[2])}, nil
		}
	}
	return nil, errBad("invalidFilter", "filtering on %q is not supported (use %s)", attr, strings.Join(allowed, ", "))
}
