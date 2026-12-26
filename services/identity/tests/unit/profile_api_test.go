package unit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/devcldkai229/glitch/services/identity/internal/application/getprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/handleavailability"
	"github.com/devcldkai229/glitch/services/identity/internal/application/provision"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updateprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
)

func TestNormalizeHandle(t *testing.T) {
	t.Parallel()
	h, n, ok := userprofile.NormalizeHandle("Alice_01")
	if !ok || h != "alice_01" || n != "alice_01" {
		t.Fatalf("got %q %q %v", h, n, ok)
	}
	if _, _, ok := userprofile.NormalizeHandle("ab"); ok {
		t.Fatal("short handle should fail")
	}
	if _, _, ok := userprofile.NormalizeHandle("bad-handle"); ok {
		t.Fatal("hyphen should fail")
	}
}

func TestHandleAvailability(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	h := &handleavailability.Handler{Repo: repo}

	ok, err := h.Handle(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("alice should be taken")
	}
	ok, err = h.Handle(context.Background(), "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("case-folded Alice should be taken")
	}
	ok, err = h.Handle(context.Background(), "bob")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("bob should be available")
	}
	if _, err := h.Handle(context.Background(), "x"); err == nil {
		t.Fatal("expected invalid handle")
	}
}

func TestHandleAvailability_SoftDeletedFreesHandle(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	now := alice.UpdatedAt
	alice.DeletedAt = &now
	_ = repo.Update(context.Background(), alice)

	h := &handleavailability.Handler{Repo: repo}
	ok, err := h.Handle(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("soft-deleted handle should be available again")
	}
}

func TestGetProfile_VisibilityPrivate(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	owner := putProfile(repo, "sub-1", "alice")
	owner.ProfileVisibility = userprofile.VisibilityPrivate
	_ = repo.Update(context.Background(), owner)
	putProfile(repo, "other", "bob")

	h := &getprofile.Handler{Repo: repo}
	viewerOther := getprofile.Viewer{Issuer: "https://auth.glitch.test", Subject: "other"}
	// A stranger sees a locked profile: basics only, no bio.
	owner.Bio = strPtr("secret bio")
	_ = repo.Update(context.Background(), owner)
	v, err := h.ByID(context.Background(), viewerOther, owner.ID)
	if err != nil || !v.Restricted || v.Bio != nil || v.Handle != "alice" {
		t.Fatalf("private to other: %+v err=%v", v, err)
	}

	viewerOwner := getprofile.Viewer{Issuer: "https://auth.glitch.test", Subject: "sub-1"}
	p, err := h.ByHandle(context.Background(), viewerOwner, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != owner.ID {
		t.Fatalf("id=%s", p.ID)
	}
}

func TestGetProfile_PublicByHandle(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	h := &getprofile.Handler{Repo: repo}
	p, err := h.ByHandle(context.Background(), getprofile.Viewer{Issuer: "iss", Subject: "stranger"}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != alice.ID {
		t.Fatalf("id=%s", p.ID)
	}
}

func TestGetProfile_UnlistedVisibleToStranger(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	alice.ProfileVisibility = userprofile.VisibilityUnlisted
	_ = repo.Update(context.Background(), alice)

	h := &getprofile.Handler{Repo: repo}
	viewer := getprofile.Viewer{Issuer: "iss", Subject: "stranger"}
	p, err := h.ByHandle(context.Background(), viewer, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != alice.ID {
		t.Fatalf("id=%s", p.ID)
	}
	p, err = h.ByID(context.Background(), viewer, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != alice.ID {
		t.Fatalf("by-id id=%s", p.ID)
	}
}

func TestGetProfile_PublicByID(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	h := &getprofile.Handler{Repo: repo}
	p, err := h.ByID(context.Background(), getprofile.Viewer{Issuer: "iss", Subject: "stranger"}, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != alice.ID {
		t.Fatalf("id=%s", p.ID)
	}
}

func TestGetProfile_SuspendedAndDeletedHidden(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	h := &getprofile.Handler{Repo: repo}
	viewer := getprofile.Viewer{Issuer: "iss", Subject: "stranger"}

	suspended := putProfile(repo, "sub-sus", "suspended_user")
	suspended.Status = userprofile.UserStatusSuspended
	_ = repo.Update(context.Background(), suspended)
	if _, err := h.ByID(context.Background(), viewer, suspended.ID); err != getprofile.ErrNotFound {
		t.Fatalf("suspended: err=%v", err)
	}

	deleted := putProfile(repo, "sub-del", "deleted_user")
	now := deleted.UpdatedAt
	deleted.DeletedAt = &now
	_ = repo.Update(context.Background(), deleted)
	if _, err := h.ByHandle(context.Background(), viewer, "deleted_user"); err != getprofile.ErrNotFound {
		t.Fatalf("soft-deleted by-handle: err=%v", err)
	}
	if _, err := h.ByID(context.Background(), viewer, deleted.ID); err != getprofile.ErrNotFound {
		t.Fatalf("soft-deleted by-id: err=%v", err)
	}
}

func TestHTTP_GetUserPrivateVisibility(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	owner := putProfile(repo, "sub-1", "alice")
	owner.ProfileVisibility = userprofile.VisibilityPrivate
	_ = repo.Update(context.Background(), owner)
	other := putProfile(repo, "other", "bob")
	other.ProfileVisibility = userprofile.VisibilityPrivate
	_ = repo.Update(context.Background(), other)
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}
	mux := onboardingMux(repo, ir)

	// okVerifier is sub-1 (owner of alice); private bob → locked view (basics only)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/users/"+other.ID.String(), nil)
	req.Header.Set("Authorization", "Bearer tok")
	mux.ServeHTTP(rr, req)
	body := rr.Body.String()
	if rr.Code != http.StatusOK || !strings.Contains(body, `"restricted":true`) || strings.Contains(body, `"bio"`) ||
		strings.Contains(body, `"locale"`) || strings.Contains(body, `"last_seen_at"`) {
		t.Fatalf("private other status=%d body=%s", rr.Code, body)
	}

	// owner can read own private profile
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/users/"+owner.ID.String(), nil)
	req.Header.Set("Authorization", "Bearer tok")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("owner private status=%d body=%s", rr.Code, rr.Body.String())
	}
}

// Another user's PUBLIC profile leaves out locale, timezone and last seen;
// the owner still gets them.
func TestHTTP_GetUserPublicProjection(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	owner := putProfile(repo, "sub-1", "alice")
	other := putProfile(repo, "other", "bob")
	seen := other.UpdatedAt
	for _, p := range []*userprofile.Profile{&owner, &other} {
		p.Locale, p.Timezone, p.LastSeenAt = strPtr("vi"), strPtr("Asia/Ho_Chi_Minh"), &seen
		_ = repo.Update(context.Background(), *p)
	}
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}
	mux := onboardingMux(repo, ir)
	get := func(id uuid.UUID) (int, string) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/users/"+id.String(), nil)
		req.Header.Set("Authorization", "Bearer tok")
		mux.ServeHTTP(rr, req)
		return rr.Code, rr.Body.String()
	}
	code, body := get(other.ID)
	if code != http.StatusOK || strings.Contains(body, `"locale"`) || strings.Contains(body, `"timezone"`) ||
		strings.Contains(body, `"last_seen_at"`) || !strings.Contains(body, `"handle":"bob"`) {
		t.Fatalf("other: %d %s", code, body)
	}
	code, body = get(owner.ID)
	if code != http.StatusOK || !strings.Contains(body, `"timezone":"Asia/Ho_Chi_Minh"`) {
		t.Fatalf("self: %d %s", code, body)
	}
}

type oneBlock struct{ blocker, blocked uuid.UUID }

func (b oneBlock) Exists(_ context.Context, blocker, blocked uuid.UUID) (bool, error) {
	return blocker == b.blocker && blocked == b.blocked, nil
}

// Someone the owner blocked cannot look the profile up (404, like an unknown
// user); the owner can still see who they blocked.
func TestGetProfile_BlockedViewerGets404(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-a", "alice")
	bob := putProfile(repo, "sub-b", "bob")
	h := &getprofile.Handler{Repo: repo, Blocks: oneBlock{blocker: alice.ID, blocked: bob.ID}}
	asBob := getprofile.Viewer{Issuer: "https://auth.glitch.test", Subject: "sub-b"}
	asAlice := getprofile.Viewer{Issuer: "https://auth.glitch.test", Subject: "sub-a"}
	if _, err := h.ByID(context.Background(), asBob, alice.ID); err != getprofile.ErrNotFound {
		t.Fatalf("blocked by id: %v", err)
	}
	if _, err := h.ByHandle(context.Background(), asBob, "alice"); err != getprofile.ErrNotFound {
		t.Fatalf("blocked by handle: %v", err)
	}
	if v, err := h.ByID(context.Background(), asAlice, bob.ID); err != nil || v.ID != bob.ID {
		t.Fatalf("blocker sees the blocked: %+v %v", v, err)
	}
}

func TestProvision_Idempotent(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	syncH := &syncprofile.Handler{Repo: repo}
	h := &provision.Handler{Sync: syncH}

	p1, err := h.Handle(context.Background(), provision.Input{
		OIDCIssuer: "https://auth.glitch.test", OIDCSubject: "sub-x", PreferredHandle: "preferred",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p1.HandleNormalized != "preferred" {
		t.Fatalf("handle=%s", p1.HandleNormalized)
	}
	p2, err := h.Handle(context.Background(), provision.Input{
		OIDCIssuer: "https://auth.glitch.test", OIDCSubject: "sub-x",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p1.ID != p2.ID {
		t.Fatalf("id changed")
	}
}

func TestHTTP_HandleAvailabilityAndProvision(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}
	mux := onboardingMux(repo, ir)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/users/handle-availability?handle=alice", nil)
	req.Header.Set("Authorization", "Bearer tok")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var avail map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &avail)
	if avail["available"] != false {
		t.Fatalf("body=%v", avail)
	}

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/internal/users/provision", strings.NewReader(
		`{"oidc_issuer":"https://auth.glitch.test","oidc_subject":"sub-new","preferred_handle":"charlie"}`,
	))
	req.Header.Set("X-Glitch-Internal-Key", "test-internal-key")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("provision status=%d body=%s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/users/by-handle/charlie", nil)
	req.Header.Set("Authorization", "Bearer tok")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("by-handle status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestHTTP_PatchMeBioLocaleTimezone(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/me", strings.NewReader(
		`{"bio":"hello","locale":"en-US","timezone":"Asia/Ho_Chi_Minh"}`,
	))
	req.Header.Set("Authorization", "Bearer tok")
	onboardingMux(repo, ir).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	if body["bio"] != "hello" || body["locale"] != "en-US" || body["timezone"] != "Asia/Ho_Chi_Minh" {
		t.Fatalf("body=%v", body)
	}
}

func TestHTTP_PatchMeProfileVisibility(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "vivian")
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}

	patch := func(body string) (int, map[string]any) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/me", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		onboardingMux(repo, ir).ServeHTTP(rr, req)
		var out map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		return rr.Code, out
	}

	code, body := patch(`{"profile_visibility":"private"}`)
	if code != http.StatusOK || body["profile_visibility"] != "PRIVATE" {
		t.Fatalf("status=%d body=%v", code, body)
	}
	if code, _ := patch(`{"profile_visibility":"EVERYONE"}`); code != http.StatusBadRequest {
		t.Fatalf("invalid visibility status=%d want 400", code)
	}
}

func TestUpdateProfile_StaleVersionConflict(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	p := putProfile(repo, "sub-ver", "veruser")
	h := &updateprofile.Handler{Repo: repo}

	bio := "first"
	out, err := h.Handle(context.Background(), updateprofile.Input{
		Issuer: p.OIDCIssuer, Subject: p.OIDCSubject, Bio: &bio,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Version != p.Version+1 {
		t.Fatalf("version=%d want %d", out.Version, p.Version+1)
	}

	// Simulate concurrent writer advancing version after our read.
	stale := out
	stale.Version = p.Version
	staleBio := "stale"
	stale.Bio = &staleBio
	ok, err := repo.UpdateIfVersion(context.Background(), stale, p.Version)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("stale expectedVersion must not update")
	}

	bio2 := "second"
	_, err = h.Handle(context.Background(), updateprofile.Input{
		Issuer: p.OIDCIssuer, Subject: p.OIDCSubject, Bio: &bio2,
	})
	if err != nil {
		t.Fatal(err)
	}
	cur, _ := repo.FindByOIDC(context.Background(), p.OIDCIssuer, p.OIDCSubject)
	if cur.Bio == nil || *cur.Bio != "second" || cur.Version != p.Version+2 {
		t.Fatalf("got bio=%v ver=%d", cur.Bio, cur.Version)
	}
}
