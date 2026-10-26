package postgres

import "errors"

var (
	ErrNotFound        = errors.New("postgres: not found")
	ErrSlugTaken       = errors.New("postgres: slug taken")
	ErrVersionConflict = errors.New("postgres: version conflict")
	ErrInvalidState    = errors.New("postgres: invalid state")
)
