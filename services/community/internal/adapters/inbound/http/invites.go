package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/createinvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/listinvites"
	"github.com/devcldkai229/glitch/services/community/internal/application/listredemptions"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewinvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/redeeminvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/revokeinvite"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

type createInviteBody struct {
	MaxUses         *int    `json:"max_uses"`
	ExpiresIn       *int64  `json:"expires_in"`
	ChannelID       *string `json:"channel_id"`
	RequireApproval bool    `json:"require_approval"`
}

func inviteJSON(r ports.InviteRow) map[string]any {
	body := map[string]any{
		"id":                 r.ID.String(),
		"community_id":       r.CommunityID.String(),
		"code_prefix":        r.CodePrefix,
		"created_by_user_id": r.CreatedByUserID.String(),
		"used_count":         r.UsedCount,
		"state":              r.State,
		"require_approval":   r.RequireApproval,
		"created_at":         r.CreatedAt.UTC().Format(time.RFC3339),
		"updated_at":         r.UpdatedAt.UTC().Format(time.RFC3339),
		"version":            r.Version,
	}
	if r.ChannelID != nil {
		body["channel_id"] = r.ChannelID.String()
	}
	if r.ExpiresAt != nil {
		body["expires_at"] = r.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if r.MaxUses != nil {
		body["max_uses"] = *r.MaxUses
	}
	return body
}

func handleCreateInvite(h *createinvite.Handler) http.HandlerFunc {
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
		var req createInviteBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil && err.Error() != "EOF" {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		var channelID *uuid.UUID
		if req.ChannelID != nil && *req.ChannelID != "" {
			cid, err := uuid.Parse(*req.ChannelID)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "channel_id must be a UUID")
				return
			}
			channelID = &cid
		}
		out, err := h.Handle(r.Context(), createinvite.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			MaxUses: req.MaxUses, ExpiresInSec: req.ExpiresIn,
			ChannelID: channelID, RequireApproval: req.RequireApproval,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		body := inviteJSON(out.Invite)
		body["code"] = out.Code
		writeJSON(w, http.StatusCreated, body)
	}
}

func handleListInvites(h *listinvites.Handler) http.HandlerFunc {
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
		rows, err := h.Handle(r.Context(), listinvites.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			items = append(items, inviteJSON(row))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleRevokeInvite(h *revokeinvite.Handler) http.HandlerFunc {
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
		inviteID, err := uuid.Parse(r.PathValue("inviteId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "inviteId must be a UUID")
			return
		}
		ver, err := parseIfMatchVersion(r.Header.Get("If-Match"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "If-Match version required")
			return
		}
		out, err := h.Handle(r.Context(), revokeinvite.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			InviteID: inviteID, ExpectedVersion: ver,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, inviteJSON(out))
	}
}

func handlePreviewInvite(h *previewinvite.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		code := r.PathValue("code")
		out, err := h.Handle(r.Context(), previewinvite.Input{Code: code})
		if err != nil {
			writeAppError(w, err)
			return
		}
		body := map[string]any{
			"invite_id":        out.InviteID.String(),
			"community_id":     out.CommunityID.String(),
			"name":             out.Name,
			"slug":             out.Slug,
			"member_count":     out.MemberCount,
			"visibility":       out.Visibility,
			"join_policy":      out.JoinPolicy,
			"require_approval": out.RequireApproval,
		}
		if out.IconObjectKey != nil {
			body["icon_object_key"] = *out.IconObjectKey
		}
		if out.ChannelID != nil {
			body["channel_id"] = out.ChannelID.String()
		}
		if out.ExpiresAt != nil {
			body["expires_at"] = out.ExpiresAt.UTC().Format(time.RFC3339)
		}
		if out.MaxUses != nil {
			body["max_uses"] = *out.MaxUses
			body["used_count"] = out.UsedCount
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func handleRedeemInvite(h *redeeminvite.Handler) http.HandlerFunc {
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
		out, err := h.Handle(r.Context(), redeeminvite.Input{
			Issuer: p.Issuer, Subject: p.Subject, Code: r.PathValue("code"), IdempotencyKey: key,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		status := http.StatusOK
		if out.Status == "PENDING" && out.Created {
			status = http.StatusAccepted
		}
		writeJSON(w, status, map[string]any{
			"membership_id": out.MembershipID.String(),
			"community_id":  out.CommunityID.String(),
			"status":        out.Status,
			"member_count":  out.MemberCount,
		})
	}
}

func handleListRedemptions(h *listredemptions.Handler) http.HandlerFunc {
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
		inviteID, err := uuid.Parse(r.PathValue("inviteId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "inviteId must be a UUID")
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
		var cursor *ports.InviteRedemptionCursor
		if raw := r.URL.Query().Get("cursor"); raw != "" {
			c, err := decodeRedemptionCursor(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid cursor")
				return
			}
			cursor = &c
		}
		rows, err := h.Handle(r.Context(), listredemptions.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, InviteID: inviteID,
			Cursor: cursor, Limit: limit,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			item := map[string]any{
				"id":               row.ID.String(),
				"invite_id":        row.InviteID.String(),
				"redeemer_user_id": row.RedeemerUserID.String(),
				"redeemed_at":      row.RedeemedAt.UTC().Format(time.RFC3339Nano),
				"result":           row.Result,
			}
			if row.MembershipID != nil {
				item["membership_id"] = row.MembershipID.String()
			}
			items = append(items, item)
		}
		resp := map[string]any{"items": items}
		if len(rows) == limit && limit > 0 {
			last := rows[len(rows)-1]
			resp["next_cursor"] = encodeRedemptionCursor(ports.InviteRedemptionCursor{
				RedeemedAt: last.RedeemedAt, ID: last.ID,
			})
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func encodeRedemptionCursor(c ports.InviteRedemptionCursor) string {
	raw := c.RedeemedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeRedemptionCursor(s string) (ports.InviteRedemptionCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return ports.InviteRedemptionCursor{}, err
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return ports.InviteRedemptionCursor{}, strconv.ErrSyntax
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return ports.InviteRedemptionCursor{}, err
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return ports.InviteRedemptionCursor{}, err
	}
	return ports.InviteRedemptionCursor{RedeemedAt: ts, ID: id}, nil
}

// invitePreviewRateLimit is a simple in-process per-IP limiter for public preview (#49).
func invitePreviewRateLimit(next http.Handler) http.Handler {
	const (
		limit  = 60
		window = time.Minute
	)
	type bucket struct {
		count int
		reset time.Time
	}
	var (
		mu   sync.Mutex
		byIP = map[string]*bucket{}
	)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		now := time.Now()
		mu.Lock()
		b, ok := byIP[ip]
		if !ok || now.After(b.reset) {
			b = &bucket{count: 0, reset: now.Add(window)}
			byIP[ip] = b
		}
		b.count++
		over := b.count > limit
		mu.Unlock()
		if over {
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many invite preview requests")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
