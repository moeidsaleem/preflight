//go:build !webembed

// Package webdist holds the built web app. Without the webembed tag (plain `go build`, tests) nothing is
// embedded and Dist returns nil, so the API still serves and MountSPA shows a short notice.
package webdist

import "io/fs"

func Dist() fs.FS { return nil }
