package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
)

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: code, Message: message})
}

func writeAppError(w http.ResponseWriter, err error) {
	var quota *apperrors.QuotaError
	if errors.As(err, &quota) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "QUOTA_EXCEEDED", "message": "plan limit reached", "feature": quota.Feature, "limit": quota.Limit,
		})
		return
	}
	switch {
	case errors.Is(err, apperrors.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, apperrors.ErrForbidden):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "forbidden")
	case errors.Is(err, apperrors.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "resource not found")
	case errors.Is(err, apperrors.ErrSlugTaken):
		writeError(w, http.StatusConflict, "SLUG_TAKEN", "slug is already taken")
	case errors.Is(err, apperrors.ErrVersionConflict):
		writeError(w, http.StatusPreconditionFailed, "VERSION_CONFLICT", "resource was updated concurrently")
	case errors.Is(err, apperrors.ErrQuotaExceeded):
		writeError(w, http.StatusConflict, "QUOTA_EXCEEDED", "owned community quota exceeded")
	case errors.Is(err, apperrors.ErrInactive):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "account is not active")
	case errors.Is(err, apperrors.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "dependency temporarily unavailable")
	case errors.Is(err, apperrors.ErrInvalidState):
		writeError(w, http.StatusConflict, "INVALID_STATE", "community is not in a valid state for this action")
	case errors.Is(err, apperrors.ErrReauthRequired):
		writeError(w, http.StatusUnauthorized, "REAUTH_REQUIRED", "recent authentication required")
	case errors.Is(err, apperrors.ErrNotMember):
		writeError(w, http.StatusForbidden, "NOT_MEMBER", "not a community member")
	case errors.Is(err, apperrors.ErrBanned):
		writeError(w, http.StatusForbidden, "BANNED", "user is banned from this community")
	case errors.Is(err, apperrors.ErrCommunityFull):
		writeError(w, http.StatusConflict, "COMMUNITY_FULL", "community member limit reached")
	case errors.Is(err, apperrors.ErrHierarchyViolation):
		writeError(w, http.StatusForbidden, "HIERARCHY_VIOLATION", "insufficient role hierarchy")
	case errors.Is(err, apperrors.ErrAlreadyBanned):
		writeError(w, http.StatusConflict, "ALREADY_BANNED", "user already has an active ban")
	case errors.Is(err, apperrors.ErrRoleNameTaken):
		writeError(w, http.StatusConflict, "ROLE_NAME_TAKEN", "role name is already taken")
	case errors.Is(err, apperrors.ErrInviteInvalid):
		writeError(w, http.StatusNotFound, "INVITE_INVALID", "invite is invalid or unavailable")
	case errors.Is(err, apperrors.ErrInviteExhausted):
		writeError(w, http.StatusGone, "INVITE_EXHAUSTED", "invite has no remaining uses")
	case errors.Is(err, apperrors.ErrTransferPending):
		writeError(w, http.StatusConflict, "TRANSFER_PENDING", "an ownership transfer is already pending")
	case errors.Is(err, apperrors.ErrTransferInvalid):
		writeError(w, http.StatusConflict, "TRANSFER_INVALID", "ownership transfer is invalid or expired")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}
