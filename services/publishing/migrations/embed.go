package migrations

import "embed"

// Files holds goose SQL migrations for the publishing schema.
//
//go:embed *.sql
var Files embed.FS
