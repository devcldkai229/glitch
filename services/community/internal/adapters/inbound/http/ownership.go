package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/acceptownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/cancelownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/createownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/getpendingownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/listauditlog"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

type createTransferBody struct {
	ToUserID string `json:"to_user_id"`
}

func transferJSON(r ports.OwnershipTransferRow) map[string]any {
	body := map[string]any{
		"id":           r.ID.String(),
		"community_id": r.CommunityID.String(),
		"from_user_id": r.FromUserID.String(),
		"to_user_id":   r.ToUserID.String(),
		"state":        r.State,
		"expires_at":   r.ExpiresAt.UTC().Format(time.RFC3339),
		"request_id":   r.RequestID.String(),
		"created_at":   r.CreatedAt.UTC().Format(time.RFC3339),
		"updated_at":   r.UpdatedAt.UTC().Format(time.RFC3339),
		"version":      r.Version,
	}
	if r.AcceptedAt != nil {
		body["accepted_at"] = r.AcceptedAt.UTC().Format(time.RFC3339)
	}
	return body
}

func handleCreateOwnershipTransfer(h *createownershiptransfer.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		rawKey := r.Header.Get("Idempotency-Key")
		if rawKey == "" {
			writeError(w, http.StatusBadRequest, "invalid_input", "Idempotency-Key required")
			return
		}
		key, err := uuid.Parse(rawKey)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "Idempotency-Key must be a UUID")
			return
		}
		var req createTransferBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		toUser, err := uuid.Parse(req.ToUserID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "to_user_id must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), createownershiptransfer.Input{
			Issuer: p.Issuer, Subject: p.Subject, AuthTime: p.AuthTime,
			CommunityID: id, ToUserID: toUser, IdempotencyKey: key,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, transferJSON(out))
	}
}

func handleAcceptOwnershipTransfer(h *acceptownershiptransfer.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		tid, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		ver, err := parseIfMatchVersion(r.Header.Get("If-Match"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "If-Match version required")
			return
		}
		out, err := h.Handle(r.Context(), acceptownershiptransfer.Input{
			Issuer: p.Issuer, Subject: p.Subject, TransferID: tid, ExpectedVersion: ver,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"transfer": transferJSON(out.Transfer),
			"community": map[string]any{
				"id":             out.Header.ID.String(),
				"owner_user_id":  out.Header.OwnerUserID.String(),
				"slug":           out.Header.Slug,
				"name":           out.Header.Name,
				"policy_version": out.Header.PolicyVersion,
				"version":        out.Header.Version,
			},
		})
	}
}

func handleCancelOwnershipTransfer(h *cancelownershiptransfer.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		tid, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		ver, err := parseIfMatchVersion(r.Header.Get("If-Match"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "If-Match version required")
			return
		}
		out, err := h.Handle(r.Context(), cancelownershiptransfer.Input{
			Issuer: p.Issuer, Subject: p.Subject, TransferID: tid, ExpectedVersion: ver,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, transferJSON(out))
	}
}

func handleGetPendingOwnershipTransfer(h *getpendingownershiptransfer.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), getpendingownershiptransfer.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
		})
		if errors.Is(err, getpendingownershiptransfer.ErrNonePending) {
			writeJSON(w, http.StatusOK, nil)
			return
		}
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, transferJSON(out))
	}
}

func handleListAuditLog(h *listauditlog.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
				return
			}
			limit = n
		}
		var resourceType *string
		if raw := r.URL.Query().Get("resource_type"); raw != "" {
			resourceType = &raw
		}
		var cursor *ports.AuditLogCursor
		if raw := r.URL.Query().Get("cursor"); raw != "" {
			c, err := decodeAuditCursor(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid cursor")
				return
			}
			cursor = &c
		}
		rows, err := h.Handle(r.Context(), listauditlog.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			ResourceType: resourceType, Cursor: cursor, Limit: limit,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			item := map[string]any{
				"id":             row.ID.String(),
				"community_id":   row.CommunityID.String(),
				"resource_type":  row.ResourceType,
				"resource_id":    row.ResourceID.String(),
				"actor_user_id":  row.ActorUserID.String(),
				"action":         row.Action,
				"policy_version": row.PolicyVersion,
				"created_at":     row.CreatedAt.UTC().Format(time.RFC3339Nano),
			}
			if row.Reason != nil {
				item["reason"] = *row.Reason
			}
			items = append(items, item)
		}
		resp := map[string]any{"items": items}
		if len(rows) == limit && limit > 0 {
			last := rows[len(rows)-1]
			resp["next_cursor"] = encodeAuditCursor(ports.AuditLogCursor{
				CreatedAt: last.CreatedAt, ID: last.ID,
			})
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func encodeAuditCursor(c ports.AuditLogCursor) string {
	raw := c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeAuditCursor(s string) (ports.AuditLogCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return ports.AuditLogCursor{}, err
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return ports.AuditLogCursor{}, strconv.ErrSyntax
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return ports.AuditLogCursor{}, err
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return ports.AuditLogCursor{}, err
	}
	return ports.AuditLogCursor{CreatedAt: ts, ID: id}, nil
}
