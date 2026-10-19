package migrations

import "embed"

// Files holds goose SQL migrations for the identity schema.
//
//go:embed *.sql
var Files embed.FS
