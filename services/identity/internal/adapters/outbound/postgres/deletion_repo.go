package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrDeletionConflict is returned when another open deletion request exists.
var ErrDeletionConflict = errors.New("postgres: open deletion request exists")

// ErrDeletionIneligible is returned when the profile cannot enter DELETION_PENDING.
var ErrDeletionIneligible = errors.New("postgres: profile not eligible for deletion")

// DeletionRepo persists identity.account_deletion_requests.
type DeletionRepo struct {
	db *DB
}

// NewDeletionRepo constructs a DeletionRepo.
func NewDeletionRepo(db *DB) *DeletionRepo {
	return &DeletionRepo{db: db}
}

const deletionColumns = `
	id, user_id, requested_at, scheduled_for, state, legal_hold,
	processed_at, failure_code, idempotency_key, created_at, updated_at, version
`

// FindByUserAndKey loads a request by UNIQUE(user_id, idempotency_key).
func (r *DeletionRepo) FindByUserAndKey(ctx context.Context, userID, key uuid.UUID) (accountdeletion.Request, error) {
	var m models.AccountDeletionRequest
	err := r.db.Gorm.WithContext(ctx).
		Select(deletionColumns).
		Where("user_id = ? AND idempotency_key = ?", userID, key).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return accountdeletion.Request{}, ErrNotFound
	}
	if err != nil {
		return accountdeletion.Request{}, fmt.Errorf("postgres: find deletion by key: %w", err)
	}
	return DeletionRequestFromModel(m), nil
}

// FindOpenByUser loads the open request for a user if any.
func (r *DeletionRepo) FindOpenByUser(ctx context.Context, userID uuid.UUID) (accountdeletion.Request, error) {
	var m models.AccountDeletionRequest
	err := r.db.Gorm.WithContext(ctx).
		Select(deletionColumns).
		Where("user_id = ? AND state IN ?", userID, []string{
			string(accountdeletion.StateRequested),
			string(accountdeletion.StateScheduled),
			string(accountdeletion.StateProcessing),
			string(accountdeletion.StatePausedLegalHold),
		}).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return accountdeletion.Request{}, ErrNotFound
	}
	if err != nil {
		return accountdeletion.Request{}, fmt.Errorf("postgres: find open deletion: %w", err)
	}
	return DeletionRequestFromModel(m), nil
}

// CreateOrGet inserts a SCHEDULED deletion request or returns the idempotent prior row.
func (r *DeletionRepo) CreateOrGet(
	ctx context.Context,
	req accountdeletion.Request,
	event *ports.DeletionRequestedPayload,
) (accountdeletion.Request, bool, error) {
	var out accountdeletion.Request
	var created bool
	err := r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.AccountDeletionRequest
		err := tx.Select(deletionColumns).
			Where("user_id = ? AND idempotency_key = ?", req.UserID, req.IdempotencyKey).
			First(&existing).Error
		if err == nil {
			out = DeletionRequestFromModel(existing)
			created = false
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("postgres: lookup deletion idempotency: %w", err)
		}

		var open models.AccountDeletionRequest
		err = tx.Select(deletionColumns).
			Where("user_id = ? AND state IN ?", req.UserID, []string{
				string(accountdeletion.StateRequested),
				string(accountdeletion.StateScheduled),
				string(accountdeletion.StateProcessing),
				string(accountdeletion.StatePausedLegalHold),
			}).
			First(&open).Error
		if err == nil {
			// A concurrent call with the same key committed between the two
			// lookups: that is a replay, not a second request.
			if open.IdempotencyKey == req.IdempotencyKey {
				out = DeletionRequestFromModel(open)
				created = false
				return nil
			}
			return ErrDeletionConflict
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("postgres: lookup open deletion: %w", err)
		}

		m := DeletionRequestToModel(req)
		if err := tx.Create(&m).Error; err != nil {
			if isUniqueViolation(err) {
				// Race on the idempotency key or the open-user partial unique.
				// The failed INSERT aborted this transaction (SQLSTATE 25P02),
				// so the replay lookup runs after rollback, below.
				return errDeletionRaced
			}
			return fmt.Errorf("postgres: insert deletion request: %w", err)
		}

		now := req.UpdatedAt
		if now.IsZero() {
			now = time.Now().UTC()
		}
		res := tx.Model(&models.UserProfile{}).
			Where("id = ? AND status = ?", req.UserID, string(userprofile.UserStatusActive)).
			Updates(map[string]any{
				"status":            string(userprofile.UserStatusDeletionPending),
				"status_changed_at": now,
				"updated_at":        now,
				"version":           gorm.Expr("version + 1"),
			})
		if res.Error != nil {
			return fmt.Errorf("postgres: mark deletion pending: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrDeletionIneligible
		}

		out = DeletionRequestFromModel(m)
		created = true
		if event == nil {
			return nil
		}
		return insertDeletionOutbox(tx, event)
	})
	if errors.Is(err, errDeletionRaced) {
		var existing models.AccountDeletionRequest
		err2 := r.db.Gorm.WithContext(ctx).Select(deletionColumns).
			Where("user_id = ? AND idempotency_key = ?", req.UserID, req.IdempotencyKey).
			First(&existing).Error
		if err2 == nil {
			return DeletionRequestFromModel(existing), false, nil
		}
		if errors.Is(err2, gorm.ErrRecordNotFound) {
			return accountdeletion.Request{}, false, ErrDeletionConflict
		}
		return accountdeletion.Request{}, false, fmt.Errorf("postgres: replay deletion lookup: %w", err2)
	}
	if err != nil {
		return accountdeletion.Request{}, false, err
	}
	return out, created, nil
}

// errDeletionRaced marks a unique violation inside CreateOrGet; resolved after rollback.
var errDeletionRaced = errors.New("postgres: deletion request raced")

func insertDeletionOutbox(tx *gorm.DB, event *ports.DeletionRequestedPayload) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("postgres: marshal deletion outbox: %w", err)
	}
	eventID, err := uuid.NewV7()
	if err != nil {
		return err
	}
	now := event.OccurredAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	ev := models.OutboxEvent{
		EventID:       eventID,
		AggregateType: "account_deletion_requests",
		AggregateID:   event.RequestID,
		EventType:     "identity.user.deletion_requested",
		SchemaVersion: 1,
		OccurredAt:    now,
		CreatedAt:     now,
		Payload:       payload,
		Traceparent:   traceOf(tx.Statement.Context),
		NextAttemptAt: &now,
	}
	if err := tx.Create(&ev).Error; err != nil {
		return fmt.Errorf("postgres: insert deletion outbox: %w", err)
	}
	return nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "unique constraint") ||
		strings.Contains(msg, "uq_account_deletion")
}
