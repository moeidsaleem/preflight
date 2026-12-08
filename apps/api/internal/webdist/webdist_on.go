//go:build webembed

package webdist

import (
	"embed"
	"io/fs"
)

// The Dockerfile copies apps/web/dist into ./dist before building with -tags webembed.
//
//go:embed all:dist
var files embed.FS

func Dist() fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		return nil
	}
	return sub
}
