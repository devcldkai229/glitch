package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/devcldkai229/glitch/services/identity/internal/application/follows"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/follow"
	"github.com/google/uuid"
)

// FollowDeps groups the GL-ADR-039 handlers.
type FollowDeps struct {
	Follow    *follows.FollowHandler
	Accept    *follows.AcceptHandler
	Remove    *follows.RemoveHandler
	List      *follows.ListHandler
	Relation  *follows.RelationHandler
	Check     *follows.CheckHandler
	Following *follows.FollowingHandler
}

type followItemJSON struct {
	UserID     string          `json:"user_id"`
	State      string          `json:"state"`
	CreatedAt  string          `json:"created_at"`
	AcceptedAt *string         `json:"accepted_at,omitempty"`
	UpdatedAt  string          `json:"updated_at"`
	User       *friendUserJSON `json:"user,omitempty"`
}

func followItem(f follow.Follow, other uuid.UUID, u *friendUserJSON) followItemJSON {
	out := followItemJSON{
		UserID: other.String(), State: string(f.State),
		CreatedAt: rfc(f.CreatedAt), UpdatedAt: rfc(f.UpdatedAt), User: u,
	}
	if f.AcceptedAt != nil {
		s := rfc(*f.AcceptedAt)
		out.AcceptedAt = &s
	}
	return out
}

// writeFollowError maps follows sentinels; nothing else is echoed.
func writeFollowError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, follows.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, follows.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "account is not allowed to access this resource")
	case errors.Is(err, follows.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, follows.ErrUnavailable):
		writeError(w, http.StatusForbidden, "follow_unavailable", "you cannot follow this user")
	case errors.Is(err, follows.ErrTooMany):
		writeError(w, http.StatusTooManyRequests, "too_many_pending", "too many pending follow requests")
	default:
		writeAppError(w, err)
	}
}

func followsUnavailable(w http.ResponseWriter, ok bool) bool {
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
	}
	return !ok
}

func queryLimit(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return 0, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "limit must be an integer")
		return 0, false
	}
	return n, true
}

// GET /me/follows?list=followers|following|requests|sent&limit&cursor
func handleListFollows(d FollowDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if followsUnavailable(w, d.List != nil) {
			return
		}
		p, ok := principalOr401(w, r)
		if !ok {
			return
		}
		limit, ok := queryLimit(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		res, err := d.List.Handle(r.Context(), follows.ListInput{
			Principal: follows.Principal{Issuer: p.Issuer, Subject: p.Subject},
			List:      q.Get("list"), Limit: limit, Cursor: q.Get("cursor"),
		})
		if err != nil {
			writeFollowError(w, err)
			return
		}
		items := make([]followItemJSON, 0, len(res.Items))
		for _, it := range res.Items {
			var u *friendUserJSON
			if it.User.ID != uuid.Nil {
				u = &friendUserJSON{
					ID: it.User.ID.String(), Handle: it.User.Handle, DisplayName: it.User.DisplayName,
					AvatarKind: string(it.User.AvatarKind), AvatarStyle: it.User.AvatarStyle, AvatarSeed: it.User.AvatarSeed,
				}
			}
			items = append(items, followItem(it.Follow, it.OtherID, u))
		}
		body := map[string]any{"items": items}
		if res.NextCursor != "" {
			body["next_cursor"] = res.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}

// POST /me/follows {user_id} → 200 {outcome, follow}
func handleFollow(d FollowDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if followsUnavailable(w, d.Follow != nil) {
			return
		}
		p, ok := principalOr401(w, r)
		if !ok {
			return
		}
		var req struct {
			UserID string `json:"user_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		target, err := uuid.Parse(req.UserID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "user_id must be a UUID")
			return
		}
		res, err := d.Follow.Handle(r.Context(), follows.FollowInput{
			Principal: follows.Principal{Issuer: p.Issuer, Subject: p.Subject}, TargetUserID: target,
		})
		if err != nil {
			writeFollowError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"outcome": res.Outcome, "follow": followItem(res.Follow, target, nil),
		})
	}
}

// GET /me/follows/{userId} → {following, followed_by, followers_count, following_count}
// GET /me/follows/self is not a route: the caller's own stats use
// GET /me/follow-stats.
func handleFollowRelation(d FollowDeps, self bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if followsUnavailable(w, d.Relation != nil) {
			return
		}
		p, ok := principalOr401(w, r)
		if !ok {
			return
		}
		in := follows.RelationInput{Principal: follows.Principal{Issuer: p.Issuer, Subject: p.Subject}}
		if !self {
			other, ok := pathUser(w, r)
			if !ok {
				return
			}
			in.OtherUserID = other
		}
		res, err := d.Relation.Handle(r.Context(), in)
		if err != nil {
			writeFollowError(w, err)
			return
		}
		body := map[string]any{
			"followers_count": res.Stats.Followers,
			"following_count": res.Stats.Following,
		}
		if !self {
			body["user_id"] = in.OtherUserID.String()
			body["following"] = nullableState(res.Relation.Following)
			body["followed_by"] = nullableState(res.Relation.FollowedBy)
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func nullableState(s follow.State) any {
	if s == "" {
		return nil
	}
	return string(s)
}

// POST /me/followers/{userId}/accept
func handleAcceptFollow(d FollowDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if followsUnavailable(w, d.Accept != nil) {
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
		f, err := d.Accept.Handle(r.Context(), follows.AcceptInput{
			Principal: follows.Principal{Issuer: p.Issuer, Subject: p.Subject}, FollowerID: other,
		})
		if err != nil {
			writeFollowError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"follow": followItem(f, other, nil)})
	}
}

// DELETE /me/follows/{userId} (unfollow / cancel) and
// DELETE /me/followers/{userId} (remove follower / decline) → 204
func handleRemoveFollow(d FollowDeps, following bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if followsUnavailable(w, d.Remove != nil) {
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
		err := d.Remove.Handle(r.Context(), follows.RemoveInput{
			Principal:   follows.Principal{Issuer: p.Issuer, Subject: p.Subject},
			OtherUserID: other, Following: following,
		})
		if err != nil {
			writeFollowError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /internal/users/follows/check {viewer_id, user_ids[]} → {following: [ids]}
func handleFollowsCheck(d FollowDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if followsUnavailable(w, d.Check != nil) {
			return
		}
		var req struct {
			ViewerID string   `json:"viewer_id"`
			UserIDs  []string `json:"user_ids"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		viewer, err := uuid.Parse(req.ViewerID)
		if err != nil || len(req.UserIDs) > follows.MaxCheckCandidates {
			writeError(w, http.StatusBadRequest, "invalid_input", "viewer_id must be a UUID and user_ids at most 500")
			return
		}
		ids := make([]uuid.UUID, 0, len(req.UserIDs))
		for _, s := range req.UserIDs {
			id, err := uuid.Parse(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "user_ids must be UUIDs")
				return
			}
			ids = append(ids, id)
		}
		out, err := d.Check.Handle(r.Context(), follows.CheckInput{Viewer: viewer, Candidates: ids})
		if err != nil {
			writeFollowError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"following": out})
	}
}

// GET /internal/users/{id}/following?limit&cursor → {user_ids, next_cursor}
func handleFollowingPage(d FollowDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if followsUnavailable(w, d.Following != nil) {
			return
		}
		viewer, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		limit, ok := queryLimit(w, r)
		if !ok {
			return
		}
		res, err := d.Following.Handle(r.Context(), follows.FollowingInput{
			Viewer: viewer, Limit: limit, Cursor: r.URL.Query().Get("cursor"),
		})
		if err != nil {
			writeFollowError(w, err)
			return
		}
		body := map[string]any{"user_ids": res.UserIDs}
		if res.NextCursor != "" {
			body["next_cursor"] = res.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}
