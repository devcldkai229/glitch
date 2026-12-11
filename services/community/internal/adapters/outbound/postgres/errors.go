package postgres

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNotFound        = errors.New("postgres: not found")
	ErrSlugTaken       = errors.New("postgres: slug taken")
	ErrVersionConflict = errors.New("postgres: version conflict")
	ErrInvalidState    = errors.New("postgres: invalid state")
	// ErrHierarchy: the actor may not touch a role at or above its own top.
	ErrHierarchy       = errors.New("postgres: role hierarchy violation")
	ErrBanned          = errors.New("postgres: banned")
	ErrCommunityFull   = errors.New("postgres: community full")
	ErrAlreadyMember   = errors.New("postgres: already member")
	ErrNotMember       = errors.New("postgres: not a member")
	ErrPendingMember   = errors.New("postgres: pending member")
	ErrAlreadyBanned   = errors.New("postgres: already banned")
	ErrRoleNameTaken   = errors.New("postgres: role name taken")
	ErrQuotaExceeded   = errors.New("postgres: quota exceeded")
	ErrInviteInvalid   = errors.New("postgres: invite invalid")
	ErrInviteExhausted = errors.New("postgres: invite exhausted")
	ErrTransferPending = errors.New("postgres: ownership transfer already pending")
	ErrTransferInvalid = errors.New("postgres: ownership transfer invalid")
)

// opsHeld maps the platform-hold CHECKs (a community taken down or delisted
// by an operator, GL-ADR-068) to ErrInvalidState.
func opsHeld(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && strings.HasPrefix(pg.ConstraintName, "chk_communities_ops_") {
		return ErrInvalidState
	}
	return err
}
