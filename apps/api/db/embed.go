// Package db embeds the goose migrations so the single binary can migrate itself.
package db

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS
