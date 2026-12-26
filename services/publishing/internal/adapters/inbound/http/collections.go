package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	app "github.com/devcldkai229/glitch/services/publishing/internal/application/glints"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
)

type handle func(pattern string, fn func(http.ResponseWriter, *http.Request, app.Principal))

// registerCollections: Collab and Trail routes (GL-ADR-038 M4, design §3.3).
func registerCollections(h handle, svc *app.Service) {
	done := func(w http.ResponseWriter, err error) {
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	h("POST /v1/collections", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		var body struct {
			Kind        string `json:"kind"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Visibility  string `json:"visibility"`
		}
		if !decode(w, r, &body) {
			return
		}
		v, err := svc.CreateCollection(r.Context(), app.CreateCollectionInput{Principal: p, Kind: body.Kind, Title: body.Title,
			Description: body.Description, Visibility: body.Visibility})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, collectionViewJSON(v))
	})
	h("GET /v1/collections/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		v, err := svc.GetCollection(r.Context(), p, id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, collectionViewJSON(v))
	})
	h("PATCH /v1/collections/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		ver, ok := ifMatch(w, r)
		if !ok {
			return
		}
		var body struct {
			Title       *string `json:"title"`
			Description *string `json:"description"`
			Visibility  *string `json:"visibility"`
		}
		if !decode(w, r, &body) {
			return
		}
		c, err := svc.PatchCollection(r.Context(), app.PatchCollectionInput{Principal: p, ID: id, Version: ver,
			Title: body.Title, Description: body.Description, Visibility: body.Visibility})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, collectionJSON(c))
	})
	h("DELETE /v1/collections/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		done(w, svc.DeleteCollection(r.Context(), p, id))
	})
	h("GET /v1/users/{id}/collections", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		cs, err := svc.ListCollections(r.Context(), p, id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": collectionsJSON(cs)})
	})
	h("GET /v1/me/collections", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		owned, joined, invites, err := svc.MyCollections(r.Context(), p)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"owned": collectionsJSON(owned), "joined": collectionsJSON(joined),
			"invites": collectionsJSON(invites)})
	})
	h("POST /v1/collections/{id}/contributors", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var body struct {
			UserID uuid.UUID `json:"user_id"`
		}
		if !decode(w, r, &body) {
			return
		}
		done(w, svc.Invite(r.Context(), p, id, body.UserID))
	})
	h("POST /v1/collections/{id}/invitation", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var body struct {
			Accept bool `json:"accept"`
		}
		if !decode(w, r, &body) {
			return
		}
		done(w, svc.RespondInvite(r.Context(), p, id, body.Accept))
	})
	h("DELETE /v1/collections/{id}/contributors/me", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		done(w, svc.Leave(r.Context(), p, id))
	})
	h("DELETE /v1/collections/{id}/contributors/{userId}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		user, ok := pathID(w, r, "userId")
		if !ok {
			return
		}
		done(w, svc.RemoveContributor(r.Context(), p, id, user))
	})
	h("POST /v1/collections/{id}/items", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var body struct {
			GlintID   uuid.UUID `json:"glint_id"`
			Milestone *string   `json:"milestone"`
		}
		if !decode(w, r, &body) {
			return
		}
		done(w, svc.AddItem(r.Context(), app.AddItemInput{Principal: p, ID: id, GlintID: body.GlintID, Milestone: body.Milestone}))
	})
	h("PATCH /v1/collections/{id}/items/{glintId}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		gid, ok := pathID(w, r, "glintId")
		if !ok {
			return
		}
		var body struct {
			Approve        bool    `json:"approve"`
			Milestone      *string `json:"milestone"`
			ClearMilestone bool    `json:"clear_milestone"`
			Position       *int    `json:"position"`
		}
		if !decode(w, r, &body) {
			return
		}
		done(w, svc.PatchItem(r.Context(), app.PatchItemInput{Principal: p, ID: id, GlintID: gid, Approve: body.Approve,
			Milestone: body.Milestone, ClearMilestone: body.ClearMilestone, Position: body.Position}))
	})
	h("DELETE /v1/collections/{id}/items/{glintId}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		gid, ok := pathID(w, r, "glintId")
		if !ok {
			return
		}
		done(w, svc.RemoveItem(r.Context(), p, id, gid))
	})
}

func collectionJSON(c ports.Collection) map[string]any {
	return map[string]any{"id": c.ID, "owner_user_id": c.OwnerID, "kind": c.Kind, "title": c.Title, "description": c.Description,
		"visibility": c.Visibility, "created_at": rfc(&c.CreatedAt), "updated_at": rfc(&c.UpdatedAt), "version": c.Version}
}

func collectionsJSON(cs []ports.Collection) []map[string]any {
	out := make([]map[string]any, len(cs))
	for i, c := range cs {
		out[i] = collectionJSON(c)
	}
	return out
}

func collectionViewJSON(v app.CollectionView) map[string]any {
	out := collectionJSON(v.Collection)
	out["role"] = v.Role
	items := make([]map[string]any, len(v.Items))
	for i, it := range v.Items {
		items[i] = map[string]any{"glint": viewJSON(it.View), "position": it.Position, "state": it.State,
			"added_by": it.AddedBy, "milestone": it.Milestone}
	}
	out["items"] = items
	people := make([]map[string]any, len(v.Contributors))
	for i, c := range v.Contributors {
		people[i] = map[string]any{"user_id": c.UserID, "state": c.State, "created_at": rfc(&c.CreatedAt)}
	}
	out["contributors"] = people
	return out
}
