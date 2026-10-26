package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	httpapi "github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovercommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/getcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmycommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/slugavailability"
	"github.com/devcldkai229/glitch/services/community/internal/application/updatecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	testIssuer = "https://fixture.example/pool"
	testClient = "community-test-client"
)

func TestCreateValidationAndQuota(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "sub-1"): {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	repo.ownedCount[owner] = apperrors.MaxOwnedCommunities
	h := &createcommunity.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), createcommunity.Input{
		Issuer: testIssuer, Subject: "sub-1", Name: "X", Slug: "x-community",
	})
	if err != apperrors.ErrQuotaExceeded {
		t.Fatalf("want quota exceeded, got %v", err)
	}
	_, err = h.Handle(context.Background(), createcommunity.Input{
		Issuer: testIssuer, Subject: "sub-1", Name: "",
	})
	if err != apperrors.ErrInvalidInput {
		t.Fatalf("want invalid input, got %v", err)
	}
}

func TestGetConcealmentPrivate404(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	viewer := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "viewer"): {ID: viewer, Status: "ACTIVE"},
	}}
	cid := uuid.Must(uuid.NewV7())
	repo := newMemRepo()
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Slug: "secret", Name: "Secret",
		Visibility: "PRIVATE", State: "ACTIVE", Version: 1,
	}
	repo.slugToID["secret"] = cid
	h := &getcommunity.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), testIssuer, "viewer", "secret", "")
	if err != apperrors.ErrNotFound {
		t.Fatalf("want NOT_FOUND concealment, got %v", err)
	}
}

func TestPatchForbiddenForNonManager(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "member"): {ID: member, Status: "ACTIVE"},
	}}
	cid := uuid.Must(uuid.NewV7())
	repo := newMemRepo()
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Slug: "pub", Name: "Pub",
		Visibility: "PUBLIC", State: "ACTIVE", Version: 1,
	}
	repo.memberships[cid.String()+"|"+member.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.EveryoneDefaultAllow}}
	h := &updatecommunity.Handler{Users: users, Repo: repo}
	name := "Hacked"
	_, err := h.Handle(context.Background(), updatecommunity.Input{
		Issuer: testIssuer, Subject: "member", CommunityID: cid, ExpectedVersion: 1, Name: &name,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestMuxCreateAndMeWithFixtureJWT(t *testing.T) {
	t.Parallel()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey}
	owner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "sub-mux"): {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier:         verifier,
		Create:           &createcommunity.Handler{Users: users, Repo: repo},
		SlugAvailability: &slugavailability.Handler{Users: users, Repo: repo},
		Discover:         &discovercommunities.Handler{Users: users, Repo: repo},
		Get:              &getcommunity.Handler{Users: users, Repo: repo},
		Preview:          &previewcommunity.Handler{Users: users, Repo: repo},
		Patch:            &updatecommunity.Handler{Users: users, Repo: repo},
		MyCommunities:    &listmycommunities.Handler{Users: users, Repo: repo},
	})

	token := signAccess(t, priv, "sub-mux")
	req := httptest.NewRequest(http.MethodPost, "/v1/communities", strings.NewReader(`{"name":"Demo","slug":"demo-mux"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil || created.ID == "" {
		t.Fatalf("decode create: %v body=%s", err, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/me/communities", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("me=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "demo-mux") {
		t.Fatalf("sidebar missing community: %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/communities/slug-availability?slug=demo-mux", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"available":false`) {
		t.Fatalf("slug avail=%d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/communities/"+created.ID+"/preview", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "general") || !strings.Contains(rec.Body.String(), `"categories"`) {
		t.Fatalf("preview body=%s", rec.Body.String())
	}
}

func signAccess(t *testing.T, priv *rsa.PrivateKey, sub string) string {
	t.Helper()
	return signAccessAt(t, priv, sub, time.Now())
}

func signAccessAt(t *testing.T, priv *rsa.PrivateKey, sub string, authAt time.Time) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": sub, "iss": testIssuer, "client_id": testClient, "token_use": "access",
		"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
		"auth_time": authAt.Unix(),
	})
	s, err := tok.SignedString(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type memRepo struct {
	mu          sync.Mutex
	headers     map[uuid.UUID]ports.CommunityHeader
	slugToID    map[string]uuid.UUID
	memberships map[string]ports.MembershipProbe
	roles       map[uuid.UUID][]role.RoleBits
	sidebar     map[uuid.UUID][]ports.SidebarRow
	ownedCount  map[uuid.UUID]int
	slugs       map[string]struct{}
	previews    map[uuid.UUID]ports.PreviewData
}

func newMemRepo() *memRepo {
	return &memRepo{
		headers:     map[uuid.UUID]ports.CommunityHeader{},
		slugToID:    map[string]uuid.UUID{},
		memberships: map[string]ports.MembershipProbe{},
		roles:       map[uuid.UUID][]role.RoleBits{},
		sidebar:     map[uuid.UUID][]ports.SidebarRow{},
		ownedCount:  map[uuid.UUID]int{},
		slugs:       map[string]struct{}{},
		previews:    map[uuid.UUID]ports.PreviewData{},
	}
}

func (m *memRepo) CountOwned(_ context.Context, ownerUserID uuid.UUID) (int, error) {
	return m.ownedCount[ownerUserID], nil
}
func (m *memRepo) SlugAvailable(_ context.Context, slugNormalized string) (bool, error) {
	_, taken := m.slugs[slugNormalized]
	return !taken, nil
}
func (m *memRepo) CreateCommunity(_ context.Context, in ports.CreateCommunityInput) (ports.CreateCommunityResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.slugs[in.SlugNormalized]; ok {
		return ports.CreateCommunityResult{}, postgres.ErrSlugTaken
	}
	m.slugs[in.SlugNormalized] = struct{}{}
	h := ports.CommunityHeader{
		ID: in.ID, OwnerUserID: in.OwnerUserID, Slug: in.Slug, Name: in.Name,
		Visibility: in.Visibility, JoinPolicy: in.JoinPolicy, MemberCount: 1,
		State: "ACTIVE", Version: 1, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.headers[in.ID] = h
	m.slugToID[in.SlugNormalized] = in.ID
	m.memberships[in.ID.String()+"|"+in.OwnerUserID.String()] = ports.MembershipProbe{ID: in.MembershipID, Status: "ACTIVE", Found: true}
	m.roles[in.ID] = []role.RoleBits{{Allow: in.EveryoneAllow}}
	m.sidebar[in.OwnerUserID] = append(m.sidebar[in.OwnerUserID], ports.SidebarRow{
		ID: in.ID, Slug: in.Slug, Name: in.Name, MemberCount: 1, JoinedAt: in.Now,
	})
	m.ownedCount[in.OwnerUserID]++
	m.previews[in.ID] = ports.PreviewData{
		Header:     h,
		Everyone:   ports.EveryoneRole{ID: in.RoleID, Allow: in.EveryoneAllow},
		Categories: []ports.CategoryRow{{ID: in.CategoryID, Name: "Chung", Position: 1024}},
		Channels: []ports.ChannelRow{
			{ID: in.GeneralID, CategoryID: &in.CategoryID, Name: "general", Slug: "general", ChannelType: "TEXT", Visibility: "INHERIT", Position: 1024},
			{ID: in.AnnouncementsID, CategoryID: &in.CategoryID, Name: "announcements", Slug: "announcements", ChannelType: "ANNOUNCEMENT", Visibility: "INHERIT", Position: 2048},
		},
	}
	return ports.CreateCommunityResult{
		ID: in.ID, Slug: in.Slug, Name: in.Name, Visibility: in.Visibility, JoinPolicy: in.JoinPolicy,
		MemberCount: 1, Version: 1, CreatedAt: in.Now, GeneralID: in.GeneralID, AnnouncementsID: in.AnnouncementsID,
	}, nil
}
func (m *memRepo) ListSidebar(_ context.Context, userID uuid.UUID) ([]ports.SidebarRow, error) {
	return m.sidebar[userID], nil
}
func (m *memRepo) GetHeaderByID(_ context.Context, id uuid.UUID) (ports.CommunityHeader, error) {
	h, ok := m.headers[id]
	if !ok {
		return ports.CommunityHeader{}, postgres.ErrNotFound
	}
	return h, nil
}
func (m *memRepo) GetHeaderBySlug(_ context.Context, slugNormalized string) (ports.CommunityHeader, error) {
	id, ok := m.slugToID[slugNormalized]
	if !ok {
		return ports.CommunityHeader{}, postgres.ErrNotFound
	}
	return m.headers[id], nil
}
func (m *memRepo) GetHeaderBatch(_ context.Context, idOrSlug string, asUUID bool, userID uuid.UUID) (ports.CommunityHeader, ports.MembershipProbe, []role.RoleBits, error) {
	var h ports.CommunityHeader
	var ok bool
	if asUUID {
		id, err := uuid.Parse(idOrSlug)
		if err != nil {
			return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, postgres.ErrNotFound
		}
		h, ok = m.headers[id]
	} else {
		id, found := m.slugToID[idOrSlug]
		if !found {
			return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, postgres.ErrNotFound
		}
		h, ok = m.headers[id]
	}
	if !ok {
		return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, postgres.ErrNotFound
	}
	mem := m.memberships[h.ID.String()+"|"+userID.String()]
	return h, mem, m.roles[h.ID], nil
}
func (m *memRepo) GetPreviewBatch(_ context.Context, idOrSlug string, asUUID bool) (ports.PreviewData, error) {
	var id uuid.UUID
	var ok bool
	if asUUID {
		parsed, err := uuid.Parse(idOrSlug)
		if err != nil {
			return ports.PreviewData{}, postgres.ErrNotFound
		}
		if _, exists := m.headers[parsed]; !exists {
			return ports.PreviewData{}, postgres.ErrNotFound
		}
		id = parsed
	} else {
		id, ok = m.slugToID[idOrSlug]
		if !ok {
			return ports.PreviewData{}, postgres.ErrNotFound
		}
	}
	p, ok := m.previews[id]
	if !ok {
		h := m.headers[id]
		return ports.PreviewData{Header: h, Everyone: ports.EveryoneRole{Allow: role.EveryoneDefaultAllow}}, nil
	}
	p.Header = m.headers[id]
	return p, nil
}
func (m *memRepo) Discover(_ context.Context, limit int, _ *ports.DiscoverCursor) ([]ports.DiscoverRow, error) {
	out := []ports.DiscoverRow{}
	for _, h := range m.headers {
		if h.Visibility == "PUBLIC" && h.State == "ACTIVE" {
			out = append(out, ports.DiscoverRow{ID: h.ID, Slug: h.Slug, Name: h.Name, MemberCount: h.MemberCount, CreatedAt: h.CreatedAt})
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (m *memRepo) PatchCommunity(_ context.Context, in ports.PatchCommunityInput) (ports.CommunityHeader, error) {
	h, ok := m.headers[in.ID]
	if !ok {
		return ports.CommunityHeader{}, postgres.ErrNotFound
	}
	if h.Version != in.ExpectedVersion {
		return ports.CommunityHeader{}, postgres.ErrVersionConflict
	}
	if in.Name != nil {
		h.Name = *in.Name
	}
	h.Version++
	h.UpdatedAt = in.Now
	m.headers[in.ID] = h
	return h, nil
}
func (m *memRepo) TransitionLifecycle(_ context.Context, in ports.LifecycleInput) (ports.CommunityHeader, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.headers[in.ID]
	if !ok {
		return ports.CommunityHeader{}, postgres.ErrNotFound
	}
	if h.Version != in.ExpectedVersion {
		return ports.CommunityHeader{}, postgres.ErrVersionConflict
	}
	switch in.Action {
	case ports.LifecycleArchive:
		if h.State != "ACTIVE" {
			return ports.CommunityHeader{}, postgres.ErrInvalidState
		}
		h.State = "ARCHIVED"
	case ports.LifecycleRestore:
		if h.State != "ARCHIVED" {
			return ports.CommunityHeader{}, postgres.ErrInvalidState
		}
		h.State = "ACTIVE"
	case ports.LifecycleDelete:
		h.State = "DELETED"
		delete(m.slugs, h.Slug)
		delete(m.slugToID, h.Slug)
	default:
		return ports.CommunityHeader{}, postgres.ErrInvalidState
	}
	h.Version++
	h.PolicyVersion++
	h.UpdatedAt = in.Now
	if in.Action == ports.LifecycleDelete {
		delete(m.headers, in.ID)
		delete(m.previews, in.ID)
	} else {
		m.headers[in.ID] = h
		if p, ok := m.previews[in.ID]; ok {
			p.Header = h
			m.previews[in.ID] = p
		}
	}
	return h, nil
}

// ensure json import used in compile (decoder in mux tests).
var _ = json.Marshal
