package migrations

import "embed"

// Files holds goose SQL migrations for the media schema.
//
//go:embed *.sql
var Files embed.FS
