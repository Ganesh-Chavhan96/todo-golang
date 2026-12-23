// Package migrations embeds the goose migrations of the todo database.
package migrations

import "embed"

// FS holds the migration files.
//
//go:embed *.sql
var FS embed.FS
