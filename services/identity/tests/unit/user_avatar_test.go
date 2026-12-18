package unit_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/application/avatar"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
)

// GET /avatars/{id}: everyone signed in sees an uploaded avatar, also of
// a locked profile, except someone its owner blocked.
func TestHTTP_UserAvatar(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	me := putProfile(repo, "sub-1", "alice") // okVerifier signs in as sub-1
	with := func(sub, handle string, edit func(*userprofile.Profile)) userprofile.Profile {
		p := putProfile(repo, sub, handle)
		p.AvatarKind = userprofile.AvatarKindObject
		p.AvatarObjectKey = strPtr("avatars/" + p.ID.String() + "/a.png")
		if edit != nil {
			edit(&p)
		}
		if err := repo.Update(ctx, p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	public := with("pub", "public_user", nil)
	private := with("priv", "private_user", func(p *userprofile.Profile) { p.ProfileVisibility = userprofile.VisibilityPrivate })
	suspended := with("susp", "suspended_user", func(p *userprofile.Profile) { p.Status = userprofile.UserStatusSuspended })
	blocker := with("blk", "blocking_user", nil)
	drawn := with("gen", "generated_user", func(p *userprofile.Profile) {
		p.AvatarKind, p.AvatarObjectKey = userprofile.AvatarKindDicebear, nil
	})

	store := newMemObjectStore()
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier:     okVerifier{},
		GetProfile:   &getprofile.Handler{Repo: repo, Blocks: oneBlock{blocker: blocker.ID, blocked: me.ID}},
		AvatarAccess: &avatar.AccessHandler{Profiles: repo, Store: store},
	})
	get := func(id string, token bool) (int, string) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/avatars/"+id, nil)
		if token {
			req.Header.Set("Authorization", "Bearer tok")
		}
		mux.ServeHTTP(rr, req)
		return rr.Code, rr.Body.String()
	}

	for _, tc := range []struct {
		name  string
		id    string
		token bool
		want  int
	}{
		{"public", public.ID.String(), true, http.StatusOK},
		{"locked profile", private.ID.String(), true, http.StatusOK},
		{"no token", public.ID.String(), false, http.StatusUnauthorized},
		{"blocked by the owner", blocker.ID.String(), true, http.StatusNotFound},
		{"suspended", suspended.ID.String(), true, http.StatusNotFound},
		{"generated avatar", drawn.ID.String(), true, http.StatusNotFound},
		{"unknown", uuid.NewString(), true, http.StatusNotFound},
		{"bad id", "nope", true, http.StatusBadRequest},
	} {
		code, body := get(tc.id, tc.token)
		if code != tc.want {
			t.Errorf("%s: status %d, want %d (%s)", tc.name, code, tc.want, body)
		}
		if signed := strings.Contains(body, tc.id+"/a.png"); signed != (tc.want == http.StatusOK) {
			t.Errorf("%s: signed=%v body=%s", tc.name, signed, body)
		}
	}
}
