package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/acceptfriend"
	"github.com/devcldkai229/glitch/services/identity/internal/application/dmeligibility"
	"github.com/devcldkai229/glitch/services/identity/internal/application/friendrelation"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listfriends"
	"github.com/devcldkai229/glitch/services/identity/internal/application/removefriend"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestfriend"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
)

// FriendDeps groups the GL-ADR-031 handlers.
type FriendDeps struct {
	Request  *requestfriend.Handler
	Accept   *acceptfriend.Handler
	Remove   *removefriend.Handler
	List     *listfriends.Handler
	Relation *friendrelation.Handler
	DM       *dmeligibility.Handler
}

type friendUserJSON struct {
	ID          string  `json:"id"`
	Handle      string  `json:"handle"`
	DisplayName string  `json:"display_name"`
	AvatarKind  string  `json:"avatar_kind"`
	AvatarStyle *string `json:"avatar_style,omitempty"`
	AvatarSeed  *string `json:"avatar_seed,omitempty"`
	// AvatarObjectKey only tells the web which upload is current; the bytes
	// come from GET /avatars/{id}.
	AvatarObjectKey *string `json:"avatar_object_key,omitempty"`
}

type friendItemJSON struct {
	ID          string          `json:"id"`
	UserID      string          `json:"user_id"`
	Relation    string          `json:"relation"`
	RequestedAt string          `json:"requested_at"`
	AcceptedAt  *string         `json:"accepted_at,omitempty"`
	UpdatedAt   string          `json:"updated_at"`
	User        *friendUserJSON `json:"user,omitempty"`
}

type friendRelationJSON struct {
	UserID       string  `json:"user_id"`
	Relation     string  `json:"relation"`
	FriendshipID *string `json:"friendship_id,omitempty"`
	// DM is OK | BLOCKING | DM_CLOSED | UNAVAILABLE (the "Message" button).
	DM string `json:"dm"`
}

func rfc(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func friendItem(f friendship.Friendship, rel friendship.Relation, other uuid.UUID, p userprofile.Profile) friendItemJSON {
	out := friendItemJSON{
		ID: f.ID.String(), UserID: other.String(), Relation: string(rel),
		RequestedAt: rfc(f.RequestedAt), UpdatedAt: rfc(f.UpdatedAt),
	}
	if f.AcceptedAt != nil {
		s := rfc(*f.AcceptedAt)
		out.AcceptedAt = &s
	}
	if p.ID != uuid.Nil {
		out.User = &friendUserJSON{
			ID: p.ID.String(), Handle: p.Handle, DisplayName: p.DisplayName,
			AvatarKind: string(p.AvatarKind), AvatarStyle: p.AvatarStyle, AvatarSeed: p.AvatarSeed,
			AvatarObjectKey: p.AvatarObjectKey,
		}
	}
	return out
}

// writeFriendError maps GL-ADR-031 sentinels; nothing else is echoed.
func writeFriendError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, requestfriend.ErrInvalidInput), errors.Is(err, acceptfriend.ErrInvalidInput),
		errors.Is(err, removefriend.ErrInvalidInput), errors.Is(err, listfriends.ErrInvalidInput),
		errors.Is(err, friendrelation.ErrInvalidInput), errors.Is(err, dmeligibility.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, requestfriend.ErrForbidden), errors.Is(err, acceptfriend.ErrForbidden),
		errors.Is(err, removefriend.ErrForbidden), errors.Is(err, listfriends.ErrForbidden),
		errors.Is(err, friendrelation.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "account is not allowed to access this resource")
	case errors.Is(err, requestfriend.ErrNotFound), errors.Is(err, acceptfriend.ErrNotFound),
		errors.Is(err, removefriend.ErrNotFound), errors.Is(err, listfriends.ErrNotFound),
		errors.Is(err, friendrelation.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, requestfriend.ErrUnavailable):
		writeError(w, http.StatusForbidden, "friend_request_unavailable", "you cannot send a friend request to this user")
	case errors.Is(err, requestfriend.ErrTooMany):
		writeError(w, http.StatusTooManyRequests, "too_many_pending", "too many pending friend requests")
	default:
		writeAppError(w, err)
	}
}

func principalOr401(w http.ResponseWriter, r *http.Request) (auth.Principal, bool) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
	}
	return p, ok
}

func pathUser(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "userId must be a UUID")
		return uuid.Nil, false
	}
	return id, true
}

func friendsUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
}

// GET /me/friends?status=accepted|incoming|outgoing&limit&cursor
func handleListFriends(d FriendDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.List == nil {
			friendsUnavailable(w)
			return
		}
		p, ok := principalOr401(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		limit := 0
		if raw := q.Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be an integer")
				return
			}
			limit = n
		}
		res, err := d.List.Handle(r.Context(), listfriends.Input{
			Issuer: p.Issuer, Subject: p.Subject, Status: q.Get("status"), Limit: limit, Cursor: q.Get("cursor"),
		})
		if err != nil {
			writeFriendError(w, err)
			return
		}
		items := make([]friendItemJSON, 0, len(res.Items))
		for _, it := range res.Items {
			items = append(items, friendItem(it.Friendship, it.Relation, it.OtherID, it.User))
		}
		body := map[string]any{"items": items}
		if res.NextCursor != "" {
			body["next_cursor"] = res.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}

// POST /me/friends {user_id} → 200 {friendship, outcome}
func handleRequestFriend(d FriendDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Request == nil {
			friendsUnavailable(w)
			return
		}
		p, ok := principalOr401(w, r)
		if !ok {
			return
		}
		var req struct {
			UserID string `json:"user_id"`
			Handle string `json:"handle"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		in := requestfriend.Input{Issuer: p.Issuer, Subject: p.Subject, TargetHandle: strings.TrimPrefix(strings.TrimSpace(req.Handle), "@")}
		if req.UserID != "" {
			target, err := uuid.Parse(req.UserID)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "user_id must be a UUID")
				return
			}
			in.TargetUserID = target
		}
		res, err := d.Request.Handle(r.Context(), in)
		if err != nil {
			writeFriendError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"outcome":    res.Outcome,
			"friendship": friendItem(res.Friendship, res.Friendship.RelationFor(res.ActorID), res.TargetID, userprofile.Profile{}),
		})
	}
}

// POST /me/friends/{userId}/accept
func handleAcceptFriend(d FriendDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Accept == nil {
			friendsUnavailable(w)
			return
		}
		p, ok := principalOr401(w, r)
		if !ok {
			return
		}
		other, ok := pathUser(w, r)
		if !ok {
			return
		}
		f, me, err := d.Accept.Handle(r.Context(), acceptfriend.Input{Issuer: p.Issuer, Subject: p.Subject, RequesterUserID: other})
		if err != nil {
			writeFriendError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"friendship": friendItem(f, f.RelationFor(me), other, userprofile.Profile{})})
	}
}

// DELETE /me/friends/{userId} → 204 (also when nothing was there: idempotent)
func handleRemoveFriend(d FriendDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Remove == nil {
			friendsUnavailable(w)
			return
		}
		p, ok := principalOr401(w, r)
		if !ok {
			return
		}
		other, ok := pathUser(w, r)
		if !ok {
			return
		}
		err := d.Remove.Handle(r.Context(), removefriend.Input{Issuer: p.Issuer, Subject: p.Subject, OtherUserID: other})
		if err != nil && !errors.Is(err, removefriend.ErrNotFound) {
			writeFriendError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /me/friends/{userId} → relation + DM eligibility (profile card)
func handleFriendRelation(d FriendDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Relation == nil {
			friendsUnavailable(w)
			return
		}
		p, ok := principalOr401(w, r)
		if !ok {
			return
		}
		other, ok := pathUser(w, r)
		if !ok {
			return
		}
		rel, err := d.Relation.Get(r.Context(), p.Issuer, p.Subject, other)
		if err != nil {
			writeFriendError(w, err)
			return
		}
		out := friendRelationJSON{UserID: other.String(), Relation: string(rel.Relation), DM: string(rel.DM)}
		if rel.FriendshipID != uuid.Nil {
			s := rel.FriendshipID.String()
			out.FriendshipID = &s
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// GET /me/friends/summary → {incoming, outgoing} (each capped at 100)
func handleFriendSummary(d FriendDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Relation == nil {
			friendsUnavailable(w)
			return
		}
		p, ok := principalOr401(w, r)
		if !ok {
			return
		}
		s, err := d.Relation.Summary(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeFriendError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"incoming": s.Incoming, "outgoing": s.Outgoing})
	}
}

// POST /internal/users/dm-eligibility {sender_id, recipient_id} → {reason, friends}
func handleDMEligibility(d FriendDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DM == nil {
			friendsUnavailable(w)
			return
		}
		var req struct {
			SenderID    string `json:"sender_id"`
			RecipientID string `json:"recipient_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		sender, err1 := uuid.Parse(req.SenderID)
		recipient, err2 := uuid.Parse(req.RecipientID)
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "sender_id and recipient_id must be UUIDs")
			return
		}
		res, err := d.DM.Handle(r.Context(), sender, recipient)
		if err != nil {
			writeFriendError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"reason": res.Reason, "friends": res.Friends})
	}
}

// GET /internal/users/{id}/friends — accepted friend ids (internal key).
func handleInternalFriendIDs(d FriendDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.List == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "friends are not configured")
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		limit := 0
		if s := r.URL.Query().Get("limit"); s != "" {
			if limit, err = strconv.Atoi(s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be a number")
				return
			}
		}
		ids, next, err := d.List.FriendIDs(r.Context(), id, r.URL.Query().Get("cursor"), limit)
		if err != nil {
			writeFriendError(w, err)
			return
		}
		body := map[string]any{"user_ids": ids}
		if next != "" {
			body["next_cursor"] = next
		}
		writeJSON(w, http.StatusOK, body)
	}
}
