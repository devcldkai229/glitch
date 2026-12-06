package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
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

func TestPatchRulesOwner(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"): {ID: owner, Status: "ACTIVE"},
	}}
	cid := uuid.Must(uuid.NewV7())
	repo := newMemRepo()
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Slug: "rules-lab", Name: "Rules Lab",
		Visibility: "PUBLIC", State: "ACTIVE", Version: 1, RulesVersion: 1,
	}
	h := &updatecommunity.Handler{Users: users, Repo: repo}
	rules := []string{"Be kind", "No spam"}
	out, err := h.Handle(context.Background(), updatecommunity.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, ExpectedVersion: 1, Rules: &rules,
	})
	if err != nil {
		t.Fatalf("patch rules: %v", err)
	}
	if out.Version != 2 || out.RulesVersion != 2 {
		t.Fatalf("want version=2 rules_version=2, got version=%d rules_version=%d", out.Version, out.RulesVersion)
	}
	if len(out.Rules) != 2 || out.Rules[0] != "Be kind" {
		t.Fatalf("unexpected rules %#v", out.Rules)
	}

	tooMany := make([]string, 21)
	for i := range tooMany {
		tooMany[i] = "r"
	}
	_, err = h.Handle(context.Background(), updatecommunity.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, ExpectedVersion: 2, Rules: &tooMany,
	})
	if err != apperrors.ErrInvalidInput {
		t.Fatalf("want invalid for >20 rules, got %v", err)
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

	// Guest (no Bearer) discover + preview
	req = httptest.NewRequest(http.MethodGet, "/v1/communities/discover?limit=10", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest discover=%d body=%s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/v1/communities/"+created.ID+"/preview", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest preview=%d body=%s", rec.Code, rec.Body.String())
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
	mu             sync.Mutex
	headers        map[uuid.UUID]ports.CommunityHeader
	slugToID       map[string]uuid.UUID
	memberships    map[string]ports.MembershipProbe
	memberRows     map[string]ports.MemberListRow // key community|user
	memberVersions map[string]int64
	roles          map[uuid.UUID][]role.RoleBits
	evalRoles      map[uuid.UUID][]role.EvalRole
	priorities     map[string]int // community|user → top priority
	sidebar        map[uuid.UUID][]ports.SidebarRow
	ownedCount     map[uuid.UUID]int
	slugs          map[string]struct{}
	previews       map[uuid.UUID]ports.PreviewData
	banned         map[string]bool // community|user
	banRecords     []memBanRecord
	roleRows       map[uuid.UUID][]ports.RoleRow // community → roles
	grants         map[string]memGrant           // community|user|role → grant
	categories     map[uuid.UUID][]ports.CategoryRow
	catState       map[uuid.UUID]string // category id → state
	channels       map[uuid.UUID]ports.ChannelDetail
	channelSlugs   map[string]uuid.UUID // community|slug → channel id
	treeOverrides  map[uuid.UUID][]ports.TreeOverrideRow
	overrides      map[string]ports.ChannelOverrideRowDetail // channel|type|principal
	invites        map[uuid.UUID]ports.InviteRow             // invite id → row
	inviteHashes   map[string]uuid.UUID                      // hex(hash) → invite id
	inviteCodes    map[uuid.UUID]string                      // invite id → raw code (test only)
	redemptions    []ports.InviteRedemptionRow
	transfers      map[uuid.UUID]ports.OwnershipTransferRow
	transfersByReq map[uuid.UUID]uuid.UUID // request_id → transfer id
	auditLog       []ports.AuditLogRow
	// authzBatchCalls counts LoadAuthzBatch calls (one DB round trip each in Postgres).
	authzBatchCalls atomic.Int64
}

type memBanRecord struct {
	CommunityID uuid.UUID
	Row         ports.BanRecordRow
}

type memGrant struct {
	MembershipID uuid.UUID
	UserID       uuid.UUID
	RoleID       uuid.UUID
	GrantedAt    time.Time
	ExpiresAt    *time.Time
}

func newMemRepo() *memRepo {
	return &memRepo{
		headers:        map[uuid.UUID]ports.CommunityHeader{},
		slugToID:       map[string]uuid.UUID{},
		memberships:    map[string]ports.MembershipProbe{},
		memberRows:     map[string]ports.MemberListRow{},
		memberVersions: map[string]int64{},
		roles:          map[uuid.UUID][]role.RoleBits{},
		evalRoles:      map[uuid.UUID][]role.EvalRole{},
		priorities:     map[string]int{},
		sidebar:        map[uuid.UUID][]ports.SidebarRow{},
		ownedCount:     map[uuid.UUID]int{},
		slugs:          map[string]struct{}{},
		previews:       map[uuid.UUID]ports.PreviewData{},
		banned:         map[string]bool{},
		banRecords:     nil,
		roleRows:       map[uuid.UUID][]ports.RoleRow{},
		grants:         map[string]memGrant{},
		categories:     map[uuid.UUID][]ports.CategoryRow{},
		catState:       map[uuid.UUID]string{},
		channels:       map[uuid.UUID]ports.ChannelDetail{},
		channelSlugs:   map[string]uuid.UUID{},
		treeOverrides:  map[uuid.UUID][]ports.TreeOverrideRow{},
		overrides:      map[string]ports.ChannelOverrideRowDetail{},
		invites:        map[uuid.UUID]ports.InviteRow{},
		inviteHashes:   map[string]uuid.UUID{},
		inviteCodes:    map[uuid.UUID]string{},
		redemptions:    nil,
		transfers:      map[uuid.UUID]ports.OwnershipTransferRow{},
		transfersByReq: map[uuid.UUID]uuid.UUID{},
		auditLog:       nil,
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
		Visibility: in.Visibility, JoinPolicy: in.JoinPolicy, MemberCount: 1, MemberLimit: in.MemberLimit,
		State: "ACTIVE", Version: 1, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.headers[in.ID] = h
	m.slugToID[in.SlugNormalized] = in.ID
	m.memberships[in.ID.String()+"|"+in.OwnerUserID.String()] = ports.MembershipProbe{ID: in.MembershipID, Status: "ACTIVE", Found: true}
	m.memberRows[in.ID.String()+"|"+in.OwnerUserID.String()] = ports.MemberListRow{
		ID: in.MembershipID, UserID: in.OwnerUserID, JoinedAt: in.Now, RoleIDs: []uuid.UUID{},
	}
	m.roles[in.ID] = []role.RoleBits{{Allow: in.EveryoneAllow}}
	m.evalRoles[in.ID] = []role.EvalRole{{ID: in.RoleID, Allow: in.EveryoneAllow, IsDefault: true, Priority: 0}}
	m.roleRows[in.ID] = []ports.RoleRow{{
		ID: in.RoleID, Name: "@everyone", Priority: 0, AllowBits: in.EveryoneAllow,
		IsDefault: true, IsManaged: true, Version: 1,
	}}
	m.sidebar[in.OwnerUserID] = append(m.sidebar[in.OwnerUserID], ports.SidebarRow{
		ID: in.ID, Slug: in.Slug, Name: in.Name, MemberCount: 1, JoinedAt: in.Now,
	})
	m.ownedCount[in.OwnerUserID]++
	m.categories[in.ID] = []ports.CategoryRow{{ID: in.CategoryID, Name: "Chung", Position: 1024, Version: 1}}
	m.catState[in.CategoryID] = "ACTIVE"
	m.channels[in.GeneralID] = ports.ChannelDetail{
		ID: in.GeneralID, CommunityID: in.ID, CategoryID: &in.CategoryID, Name: "general", Slug: "general",
		ChannelType: "TEXT", Visibility: "INHERIT", Position: 1024, State: "ACTIVE", PermissionVersion: 1, Version: 1, UpdatedAt: in.Now,
	}
	m.channels[in.AnnouncementsID] = ports.ChannelDetail{
		ID: in.AnnouncementsID, CommunityID: in.ID, CategoryID: &in.CategoryID, Name: "announcements", Slug: "announcements",
		ChannelType: "ANNOUNCEMENT", Visibility: "INHERIT", Position: 2048, State: "ACTIVE", PermissionVersion: 1, Version: 1, UpdatedAt: in.Now,
	}
	m.channelSlugs[in.ID.String()+"|general"] = in.GeneralID
	m.channelSlugs[in.ID.String()+"|announcements"] = in.AnnouncementsID
	m.previews[in.ID] = ports.PreviewData{
		Header:     h,
		Everyone:   ports.EveryoneRole{ID: in.RoleID, Allow: in.EveryoneAllow},
		Categories: []ports.CategoryRow{{ID: in.CategoryID, Name: "Chung", Position: 1024, Version: 1}},
		Channels: []ports.ChannelRow{
			{ID: in.GeneralID, CategoryID: &in.CategoryID, Name: "general", Slug: "general", ChannelType: "TEXT", Visibility: "INHERIT", Position: 1024, State: "ACTIVE"},
			{ID: in.AnnouncementsID, CategoryID: &in.CategoryID, Name: "announcements", Slug: "announcements", ChannelType: "ANNOUNCEMENT", Visibility: "INHERIT", Position: 2048, State: "ACTIVE"},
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
	if in.Description != nil {
		h.Description = in.Description
	}
	if in.Visibility != nil {
		h.Visibility = *in.Visibility
	}
	if in.JoinPolicy != nil {
		h.JoinPolicy = *in.JoinPolicy
	}
	if in.IconObjectKey != nil {
		h.IconObjectKey = in.IconObjectKey
	}
	if in.BannerObjectKey != nil {
		h.BannerObjectKey = in.BannerObjectKey
	}
	if in.Rules != nil {
		h.Rules = append([]string(nil), (*in.Rules)...)
		h.RulesVersion++
	}
	if in.AI != nil {
		h.AI = *in.AI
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
func (m *memRepo) JoinCommunity(_ context.Context, in ports.JoinInput) (ports.JoinResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.UserID.String()
	if m.banned[key] {
		return ports.JoinResult{}, postgres.ErrBanned
	}
	h, ok := m.headers[in.CommunityID]
	if !ok {
		return ports.JoinResult{}, postgres.ErrNotFound
	}
	if mem, ok := m.memberships[key]; ok && (mem.Status == "ACTIVE" || mem.Status == "PENDING") {
		return ports.JoinResult{MembershipID: mem.ID, Status: mem.Status, MemberCount: h.MemberCount, Created: false}, nil
	}
	if in.TargetStatus == "ACTIVE" {
		if h.MemberLimit != nil && h.MemberCount >= *h.MemberLimit {
			return ports.JoinResult{}, postgres.ErrCommunityFull
		}
		h.MemberCount++
		m.headers[in.CommunityID] = h
	}
	mid := in.MembershipID
	m.memberships[key] = ports.MembershipProbe{ID: mid, Status: in.TargetStatus, Found: true}
	if in.TargetStatus == "ACTIVE" {
		m.memberRows[key] = ports.MemberListRow{ID: mid, UserID: in.UserID, JoinedAt: in.Now, RoleIDs: []uuid.UUID{}}
	}
	return ports.JoinResult{MembershipID: mid, Status: in.TargetStatus, MemberCount: h.MemberCount, Created: true}, nil
}
func (m *memRepo) LeaveCommunity(_ context.Context, in ports.LeaveInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.UserID.String()
	mem, ok := m.memberships[key]
	if !ok || mem.Status != "ACTIVE" {
		return postgres.ErrNotMember
	}
	mem.Status = "LEFT"
	m.memberships[key] = mem
	delete(m.memberRows, key)
	h := m.headers[in.CommunityID]
	if h.MemberCount > 0 {
		h.MemberCount--
		m.headers[in.CommunityID] = h
	}
	return nil
}
func (m *memRepo) ListMembers(_ context.Context, communityID uuid.UUID, _ *ports.MemberCursor, limit int) ([]ports.MemberListRow, error) {
	out := []ports.MemberListRow{}
	prefix := communityID.String() + "|"
	for k, row := range m.memberRows {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			out = append(out, row)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (m *memRepo) GetMemberCard(_ context.Context, communityID, userID uuid.UUID) (ports.MemberCard, error) {
	row, ok := m.memberRows[communityID.String()+"|"+userID.String()]
	if !ok {
		return ports.MemberCard{}, postgres.ErrNotFound
	}
	return ports.MemberCard{
		MembershipID: row.ID, UserID: row.UserID, Nickname: row.Nickname,
		JoinedAt: row.JoinedAt, MutedUntil: row.MutedUntil, Status: "ACTIVE", RoleIDs: row.RoleIDs,
	}, nil
}
func (m *memRepo) LoadAuthzSnapshot(_ context.Context, communityID, userID uuid.UUID, channelID *uuid.UUID) (ports.AuthzSnapshot, error) {
	h, ok := m.headers[communityID]
	if !ok {
		return ports.AuthzSnapshot{Found: false}, nil
	}
	mem, ok := m.memberships[communityID.String()+"|"+userID.String()]
	if !ok {
		return ports.AuthzSnapshot{Found: false}, nil
	}
	snap := ports.AuthzSnapshot{
		MembershipID: mem.ID, MemberStatus: mem.Status, OwnerUserID: h.OwnerUserID,
		CommunityState: h.State, PolicyVersion: h.PolicyVersion, Roles: m.evalRoles[communityID], Found: true,
	}
	if channelID != nil {
		if ch, ok := m.channels[*channelID]; ok && ch.CommunityID == communityID && ch.State != "DELETED" {
			snap.Channel = &role.ChannelEval{
				ID: ch.ID, CommunityID: communityID, Visibility: ch.Visibility,
				State: ch.State, ChannelType: ch.ChannelType, PermissionVersion: ch.PermissionVersion,
				SlowmodeSeconds: ch.SlowmodeSeconds,
			}
			if row, ok := m.memberRows[communityID.String()+"|"+userID.String()]; ok {
				snap.MutedUntil = row.MutedUntil
			}
			for _, o := range m.treeOverrides[communityID] {
				if o.ChannelID == *channelID {
					snap.Overrides = append(snap.Overrides, role.ChannelOverride{
						PrincipalType: o.PrincipalType, PrincipalID: o.PrincipalID,
						Allow: o.Allow, Deny: o.Deny,
					})
				}
			}
		}
		if snap.Channel == nil {
			return ports.AuthzSnapshot{}, postgres.ErrNotFound
		}
	}
	return snap, nil
}

// LoadAuthzBatch mirrors the SQL contract: only live channels, only communities
// where the user has a membership row, overrides grouped by channel.
func (m *memRepo) LoadAuthzBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) (ports.AuthzBatch, error) {
	out := ports.AuthzBatch{
		Channels:    map[uuid.UUID]role.ChannelEval{},
		Communities: map[uuid.UUID]*ports.CommunityAuthz{},
		Overrides:   map[uuid.UUID][]role.ChannelOverride{},
	}
	m.authzBatchCalls.Add(1)
	for _, id := range channelIDs {
		ch, ok := m.channels[id]
		if !ok || ch.State == "DELETED" {
			continue
		}
		snap, err := m.LoadAuthzSnapshot(ctx, ch.CommunityID, userID, &id)
		if err != nil {
			return ports.AuthzBatch{}, err
		}
		if !snap.Found {
			out.Channels[id] = role.ChannelEval{ID: id, CommunityID: ch.CommunityID, State: ch.State}
			continue
		}
		out.Channels[id] = *snap.Channel
		out.Overrides[id] = snap.Overrides
		out.Communities[ch.CommunityID] = &ports.CommunityAuthz{
			MembershipID: snap.MembershipID, MemberStatus: snap.MemberStatus, MutedUntil: snap.MutedUntil,
			RolesVersion: snap.RolesVersion, OwnerUserID: snap.OwnerUserID, CommunityState: snap.CommunityState,
			PolicyVersion: snap.PolicyVersion, Roles: snap.Roles,
		}
	}
	return out, nil
}

func (m *memRepo) ListActiveCommunityIDs(_ context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []uuid.UUID{}
	suffix := "|" + userID.String()
	for key, mem := range m.memberships {
		if mem.Status != "ACTIVE" || !strings.HasSuffix(key, suffix) {
			continue
		}
		cid, err := uuid.Parse(strings.TrimSuffix(key, suffix))
		if err == nil {
			out = append(out, cid)
		}
	}
	return out, nil
}

func (m *memRepo) PatchMembership(_ context.Context, in ports.PatchMembershipInput) (ports.MemberCard, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.UserID.String()
	mem, ok := m.memberships[key]
	if !ok || mem.Status != "ACTIVE" {
		return ports.MemberCard{}, postgres.ErrNotFound
	}
	row, ok := m.memberRows[key]
	if !ok {
		row = ports.MemberListRow{ID: mem.ID, UserID: in.UserID}
	}
	ver := m.memberVersions[key]
	if ver == 0 {
		ver = 1
	}
	if ver != in.ExpectedVersion {
		return ports.MemberCard{}, postgres.ErrVersionConflict
	}
	if in.SetNickname {
		row.Nickname = in.Nickname
	}
	if in.SetMute {
		row.MutedUntil = in.MutedUntil
	}
	ver++
	m.memberVersions[key] = ver
	m.memberRows[key] = row
	return ports.MemberCard{
		MembershipID: mem.ID, UserID: in.UserID, Nickname: row.Nickname, JoinedAt: row.JoinedAt,
		MutedUntil: row.MutedUntil, Status: "ACTIVE", Version: ver, RoleIDs: row.RoleIDs,
	}, nil
}
func (m *memRepo) ListJoinRequests(_ context.Context, communityID uuid.UUID, _ *ports.JoinRequestCursor, limit int) ([]ports.JoinRequestRow, error) {
	out := []ports.JoinRequestRow{}
	prefix := communityID.String() + "|"
	for k, mem := range m.memberships {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix && mem.Status == "PENDING" {
			uid, _ := uuid.Parse(k[len(prefix):])
			out = append(out, ports.JoinRequestRow{ID: mem.ID, UserID: uid, CreatedAt: time.Now().UTC()})
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (m *memRepo) ResolveJoinRequest(_ context.Context, in ports.ResolveJoinInput) (ports.ResolveJoinResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.UserID.String()
	mem, ok := m.memberships[key]
	if !ok {
		return ports.ResolveJoinResult{}, postgres.ErrNotFound
	}
	h := m.headers[in.CommunityID]
	if mem.Status == "ACTIVE" && in.Action == ports.ResolveJoinApprove {
		return ports.ResolveJoinResult{MembershipID: mem.ID, Status: "ACTIVE", MemberCount: h.MemberCount, Idempotent: true}, nil
	}
	if mem.Status != "PENDING" {
		return ports.ResolveJoinResult{}, postgres.ErrNotFound
	}
	switch in.Action {
	case ports.ResolveJoinApprove:
		if h.MemberLimit != nil && h.MemberCount >= *h.MemberLimit {
			return ports.ResolveJoinResult{}, postgres.ErrCommunityFull
		}
		mem.Status = "ACTIVE"
		m.memberships[key] = mem
		h.MemberCount++
		m.headers[in.CommunityID] = h
		m.memberRows[key] = ports.MemberListRow{ID: mem.ID, UserID: in.UserID, JoinedAt: in.Now, RoleIDs: []uuid.UUID{}}
		return ports.ResolveJoinResult{MembershipID: mem.ID, Status: "ACTIVE", MemberCount: h.MemberCount}, nil
	case ports.ResolveJoinReject:
		mem.Status = "LEFT"
		m.memberships[key] = mem
		return ports.ResolveJoinResult{MembershipID: mem.ID, Status: "LEFT", MemberCount: h.MemberCount}, nil
	default:
		return ports.ResolveJoinResult{}, postgres.ErrInvalidState
	}
}
func (m *memRepo) KickMember(_ context.Context, in ports.KickMemberInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.UserID.String()
	mem, ok := m.memberships[key]
	if !ok || mem.Status != "ACTIVE" {
		return postgres.ErrNotMember
	}
	mem.Status = "KICKED"
	m.memberships[key] = mem
	delete(m.memberRows, key)
	h := m.headers[in.CommunityID]
	if h.MemberCount > 0 {
		h.MemberCount--
		m.headers[in.CommunityID] = h
	}
	return nil
}
func (m *memRepo) MembershipUser(_ context.Context, communityID, membershipID uuid.UUID) (uuid.UUID, error) {
	prefix := communityID.String() + "|"
	for k, mem := range m.memberships {
		if strings.HasPrefix(k, prefix) && mem.ID == membershipID && mem.Status == "ACTIVE" {
			return uuid.MustParse(strings.TrimPrefix(k, prefix)), nil
		}
	}
	return uuid.Nil, postgres.ErrNotFound
}
func (m *memRepo) LoadMemberPriorities(_ context.Context, communityID, userID uuid.UUID) (int, bool, error) {
	mem, ok := m.memberships[communityID.String()+"|"+userID.String()]
	if !ok || mem.Status != "ACTIVE" {
		return 0, false, nil
	}
	if p, ok := m.priorities[communityID.String()+"|"+userID.String()]; ok {
		return p, true, nil
	}
	return role.TopPriority(m.evalRoles[communityID]), true, nil
}
func (m *memRepo) BanMember(_ context.Context, in ports.BanMemberInput) (ports.BanRecordRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.UserID.String()
	for _, b := range m.banRecords {
		if b.CommunityID == in.CommunityID && b.Row.UserID == in.UserID && b.Row.Status == "ACTIVE" {
			return ports.BanRecordRow{}, postgres.ErrAlreadyBanned
		}
	}
	mem, ok := m.memberships[key]
	wasActive := ok && mem.Status == "ACTIVE"
	if !ok {
		mem = ports.MembershipProbe{ID: in.MembershipID, Status: "BANNED", Found: true}
	} else {
		mem.Status = "BANNED"
	}
	m.memberships[key] = mem
	delete(m.memberRows, key)
	if wasActive {
		h := m.headers[in.CommunityID]
		if h.MemberCount > 0 {
			h.MemberCount--
			m.headers[in.CommunityID] = h
		}
	}
	m.banned[key] = true
	row := ports.BanRecordRow{
		ID: in.BanRecordID, UserID: in.UserID, ActorUserID: in.ActorUserID,
		Reason: in.Reason, StartsAt: in.Now, EndsAt: in.EndsAt, Status: "ACTIVE", Version: 1,
	}
	if row.ID == uuid.Nil {
		row.ID = uuid.Must(uuid.NewV7())
	}
	m.banRecords = append(m.banRecords, memBanRecord{CommunityID: in.CommunityID, Row: row})
	return row, nil
}
func (m *memRepo) UnbanMember(_ context.Context, in ports.UnbanMemberInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.UserID.String()
	found := false
	for i, b := range m.banRecords {
		if b.CommunityID == in.CommunityID && b.Row.UserID == in.UserID && b.Row.Status == "ACTIVE" {
			now := in.Now
			b.Row.Status = "REVOKED"
			b.Row.RevokedAt = &now
			b.Row.Version++
			m.banRecords[i] = b
			found = true
			break
		}
	}
	if !found {
		return postgres.ErrNotFound
	}
	delete(m.banned, key)
	mem, ok := m.memberships[key]
	if !ok {
		m.memberships[key] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "LEFT", Found: true}
	} else {
		mem.Status = "LEFT"
		m.memberships[key] = mem
	}
	delete(m.memberRows, key)
	return nil
}
func (m *memRepo) ListActiveBans(_ context.Context, communityID uuid.UUID, cursorUserID *uuid.UUID, limit int) ([]ports.BanRecordRow, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	out := make([]ports.BanRecordRow, 0)
	for _, b := range m.banRecords {
		if b.CommunityID != communityID || b.Row.Status != "ACTIVE" {
			continue
		}
		if cursorUserID != nil && !(b.Row.UserID.String() > cursorUserID.String()) {
			continue
		}
		out = append(out, b.Row)
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].UserID.String() < out[i].UserID.String() {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (m *memRepo) ListBanHistory(_ context.Context, communityID, userID uuid.UUID, cursor *ports.BanHistoryCursor, limit int) ([]ports.BanRecordRow, error) {
	if limit <= 0 {
		limit = 50
	}
	now := time.Now().UTC()
	key := communityID.String() + "|" + userID.String()
	for i, b := range m.banRecords {
		if b.CommunityID != communityID || b.Row.UserID != userID || b.Row.Status != "ACTIVE" {
			continue
		}
		if b.Row.EndsAt != nil && !b.Row.EndsAt.After(now) {
			b.Row.Status = "EXPIRED"
			b.Row.Version++
			m.banRecords[i] = b
			delete(m.banned, key)
		}
	}
	out := make([]ports.BanRecordRow, 0)
	for _, b := range m.banRecords {
		if b.CommunityID != communityID || b.Row.UserID != userID {
			continue
		}
		if cursor != nil {
			if b.Row.StartsAt.After(cursor.StartsAt) ||
				(b.Row.StartsAt.Equal(cursor.StartsAt) && b.Row.ID.String() >= cursor.ID.String()) {
				continue
			}
		}
		out = append(out, b.Row)
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].StartsAt.After(out[i].StartsAt) ||
				(out[j].StartsAt.Equal(out[i].StartsAt) && out[j].ID.String() > out[i].ID.String()) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (m *memRepo) ListRoles(_ context.Context, communityID uuid.UUID) ([]ports.RoleRow, int64, error) {
	h, ok := m.headers[communityID]
	if !ok {
		return nil, 0, postgres.ErrNotFound
	}
	rows := append([]ports.RoleRow(nil), m.roleRows[communityID]...)
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].Priority > rows[i].Priority ||
				(rows[j].Priority == rows[i].Priority && rows[j].ID.String() < rows[i].ID.String()) {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
	return rows, h.PolicyVersion, nil
}
func (m *memRepo) GetRole(_ context.Context, communityID, roleID uuid.UUID) (ports.RoleRow, error) {
	for _, r := range m.roleRows[communityID] {
		if r.ID == roleID {
			return r, nil
		}
	}
	return ports.RoleRow{}, postgres.ErrNotFound
}
func (m *memRepo) CreateRole(_ context.Context, in ports.CreateRoleInput) (ports.RoleRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.headers[in.CommunityID]
	if !ok {
		return ports.RoleRow{}, postgres.ErrNotFound
	}
	if len(m.roleRows[in.CommunityID]) >= apperrors.MaxRolesPerCommunity {
		return ports.RoleRow{}, postgres.ErrQuotaExceeded
	}
	for _, r := range m.roleRows[in.CommunityID] {
		if r.Name == in.Name {
			return ports.RoleRow{}, postgres.ErrRoleNameTaken
		}
	}
	row := ports.RoleRow{
		ID: in.RoleID, Name: in.Name, Priority: in.Priority,
		AllowBits: in.AllowBits, DenyBits: in.DenyBits, ColorHex: in.ColorHex, Version: 1,
	}
	m.roleRows[in.CommunityID] = append(m.roleRows[in.CommunityID], row)
	h.PolicyVersion++
	m.headers[in.CommunityID] = h
	return row, nil
}
func (m *memRepo) PatchRole(_ context.Context, in ports.PatchRoleInput) (ports.RoleRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := m.roleRows[in.CommunityID]
	for i, r := range rows {
		if r.ID != in.RoleID {
			continue
		}
		if r.Version != in.ExpectedVersion {
			return ports.RoleRow{}, postgres.ErrVersionConflict
		}
		if r.IsDefault {
			if in.SetName && in.Name != "@everyone" {
				return ports.RoleRow{}, postgres.ErrInvalidState
			}
			if in.SetPriority && in.Priority != 0 {
				return ports.RoleRow{}, postgres.ErrInvalidState
			}
		}
		if in.SetName {
			for _, o := range rows {
				if o.ID != r.ID && o.Name == in.Name {
					return ports.RoleRow{}, postgres.ErrRoleNameTaken
				}
			}
			r.Name = in.Name
		}
		if in.SetPriority {
			r.Priority = in.Priority
		}
		if in.SetColor {
			r.ColorHex = in.ColorHex
		}
		if in.SetAllow {
			r.AllowBits = in.AllowBits
		}
		if in.SetDeny {
			r.DenyBits = in.DenyBits
		}
		r.Version++
		rows[i] = r
		m.roleRows[in.CommunityID] = rows
		h := m.headers[in.CommunityID]
		h.PolicyVersion++
		m.headers[in.CommunityID] = h
		return r, nil
	}
	return ports.RoleRow{}, postgres.ErrNotFound
}
func (m *memRepo) DeleteRole(_ context.Context, in ports.DeleteRoleInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := m.roleRows[in.CommunityID]
	for i, r := range rows {
		if r.ID != in.RoleID {
			continue
		}
		if r.IsDefault || r.IsManaged {
			return postgres.ErrInvalidState
		}
		m.roleRows[in.CommunityID] = append(rows[:i], rows[i+1:]...)
		for k, g := range m.grants {
			if g.RoleID == in.RoleID {
				delete(m.grants, k)
			}
		}
		h := m.headers[in.CommunityID]
		h.PolicyVersion++
		m.headers[in.CommunityID] = h
		return nil
	}
	return postgres.ErrNotFound
}
func (m *memRepo) ReorderRoles(_ context.Context, in ports.ReorderRolesInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := m.roleRows[in.CommunityID]
	for _, item := range in.Items {
		found := false
		for i, r := range rows {
			if r.ID != item.RoleID {
				continue
			}
			found = true
			if r.IsDefault && item.Priority != 0 {
				return postgres.ErrInvalidState
			}
			if !in.ActorIsOwner && (r.Priority >= in.ActorTop || item.Priority >= in.ActorTop) {
				return postgres.ErrHierarchy
			}
			if r.Version != item.ExpectedVersion {
				return postgres.ErrVersionConflict
			}
			r.Priority = item.Priority
			r.Version++
			rows[i] = r
		}
		if !found {
			return postgres.ErrNotFound
		}
	}
	m.roleRows[in.CommunityID] = rows
	h := m.headers[in.CommunityID]
	h.PolicyVersion++
	m.headers[in.CommunityID] = h
	return nil
}
func (m *memRepo) GrantRole(_ context.Context, in ports.GrantRoleInput) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.UserID.String()
	mem, ok := m.memberships[key]
	if !ok || mem.Status != "ACTIVE" {
		return false, postgres.ErrNotMember
	}
	roleRow, err := m.GetRole(context.Background(), in.CommunityID, in.RoleID)
	if err != nil {
		return false, err
	}
	if roleRow.IsDefault {
		return false, postgres.ErrInvalidState
	}
	gkey := key + "|" + in.RoleID.String()
	if _, exists := m.grants[gkey]; exists {
		return false, nil
	}
	m.grants[gkey] = memGrant{
		MembershipID: mem.ID, UserID: in.UserID, RoleID: in.RoleID,
		GrantedAt: in.Now, ExpiresAt: in.ExpiresAt,
	}
	return true, nil
}
func (m *memRepo) RevokeRole(_ context.Context, in ports.RevokeRoleInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.UserID.String()
	mem, ok := m.memberships[key]
	if !ok || mem.Status != "ACTIVE" {
		return postgres.ErrNotMember
	}
	_ = mem
	gkey := key + "|" + in.RoleID.String()
	if _, exists := m.grants[gkey]; !exists {
		return postgres.ErrNotFound
	}
	delete(m.grants, gkey)
	return nil
}
func (m *memRepo) ListRoleMembers(_ context.Context, communityID, roleID uuid.UUID, cursorMembershipID *uuid.UUID, limit int) ([]ports.RoleMemberRow, error) {
	if limit <= 0 {
		limit = 50
	}
	now := time.Now().UTC()
	out := make([]ports.RoleMemberRow, 0)
	prefix := communityID.String() + "|"
	for k, g := range m.grants {
		if g.RoleID != roleID || len(k) < len(prefix) || k[:len(prefix)] != prefix {
			continue
		}
		if g.ExpiresAt != nil && !g.ExpiresAt.After(now) {
			continue
		}
		if cursorMembershipID != nil && !(g.MembershipID.String() > cursorMembershipID.String()) {
			continue
		}
		out = append(out, ports.RoleMemberRow{
			MembershipID: g.MembershipID, UserID: g.UserID,
			GrantedAt: g.GrantedAt, ExpiresAt: g.ExpiresAt,
		})
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].MembershipID.String() < out[i].MembershipID.String() {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memRepo) LoadChannelTree(_ context.Context, communityID, userID uuid.UUID) (ports.ChannelTreeData, error) {
	h, ok := m.headers[communityID]
	if !ok {
		return ports.ChannelTreeData{}, nil
	}
	mem := m.memberships[communityID.String()+"|"+userID.String()]
	out := ports.ChannelTreeData{
		OwnerUserID: h.OwnerUserID, CommunityState: h.State, PolicyVersion: h.PolicyVersion,
		RolesVersion: 1, MembershipID: mem.ID, MemberStatus: mem.Status,
		Roles: m.evalRoles[communityID], Categories: append([]ports.CategoryRow{}, m.categories[communityID]...),
		Overrides: m.treeOverrides[communityID], Found: true,
	}
	for _, ch := range m.channels {
		if ch.CommunityID != communityID || ch.State == "DELETED" {
			continue
		}
		out.Channels = append(out.Channels, ports.ChannelRow{
			ID: ch.ID, CategoryID: ch.CategoryID, Name: ch.Name, Slug: ch.Slug,
			ChannelType: ch.ChannelType, Visibility: ch.Visibility, Topic: ch.Topic,
			Position: ch.Position, NSFW: ch.NSFW, State: ch.State,
			PermissionVersion: ch.PermissionVersion, Version: ch.Version,
		})
	}
	return out, nil
}

func (m *memRepo) CreateCategory(_ context.Context, in ports.CreateCategoryInput) (ports.CategoryRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cats := m.categories[in.CommunityID]
	if len(cats) >= apperrors.MaxCategoriesPerCommunity {
		return ports.CategoryRow{}, postgres.ErrQuotaExceeded
	}
	pos := 1024.0
	for _, c := range cats {
		if c.Position >= pos {
			pos = c.Position + 1024
		}
	}
	row := ports.CategoryRow{ID: in.CategoryID, Name: in.Name, Position: pos, Version: 1}
	m.categories[in.CommunityID] = append(cats, row)
	m.catState[in.CategoryID] = "ACTIVE"
	h := m.headers[in.CommunityID]
	h.PolicyVersion++
	m.headers[in.CommunityID] = h
	return row, nil
}

func (m *memRepo) PatchCategory(_ context.Context, in ports.PatchCategoryInput) (ports.CategoryRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cats := m.categories[in.CommunityID]
	for i, c := range cats {
		if c.ID != in.CategoryID {
			continue
		}
		if c.Version != in.ExpectedVersion {
			return ports.CategoryRow{}, postgres.ErrVersionConflict
		}
		if in.Name != nil {
			c.Name = *in.Name
		}
		if in.BeforeID != nil || in.AfterID != nil {
			c.Position += 0.5
		}
		c.Version++
		cats[i] = c
		m.categories[in.CommunityID] = cats
		h := m.headers[in.CommunityID]
		h.PolicyVersion++
		m.headers[in.CommunityID] = h
		return c, nil
	}
	return ports.CategoryRow{}, postgres.ErrNotFound
}

func (m *memRepo) ArchiveCategory(_ context.Context, in ports.ArchiveCategoryInput) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.catState[in.CategoryID]
	if st == "ARCHIVED" || st == "DELETED" {
		return true, nil
	}
	if st != "ACTIVE" {
		return false, postgres.ErrNotFound
	}
	m.catState[in.CategoryID] = "ARCHIVED"
	cats := m.categories[in.CommunityID]
	kept := cats[:0]
	for _, c := range cats {
		if c.ID != in.CategoryID {
			kept = append(kept, c)
		}
	}
	m.categories[in.CommunityID] = kept
	for id, ch := range m.channels {
		if ch.CommunityID == in.CommunityID && ch.CategoryID != nil && *ch.CategoryID == in.CategoryID {
			ch.CategoryID = nil
			m.channels[id] = ch
		}
	}
	h := m.headers[in.CommunityID]
	h.PolicyVersion++
	m.headers[in.CommunityID] = h
	return false, nil
}

func (m *memRepo) CreateChannel(_ context.Context, in ports.CreateChannelInput) (ports.ChannelDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.CommunityID.String() + "|" + in.Slug
	if _, ok := m.channelSlugs[key]; ok {
		return ports.ChannelDetail{}, postgres.ErrSlugTaken
	}
	n := 0
	for _, ch := range m.channels {
		if ch.CommunityID == in.CommunityID && ch.State != "DELETED" {
			n++
		}
	}
	if n >= apperrors.MaxChannelsPerCommunity {
		return ports.ChannelDetail{}, postgres.ErrQuotaExceeded
	}
	pos := 1024.0
	for _, ch := range m.channels {
		sameCat := (in.CategoryID == nil && ch.CategoryID == nil) ||
			(in.CategoryID != nil && ch.CategoryID != nil && *in.CategoryID == *ch.CategoryID)
		if ch.CommunityID == in.CommunityID && sameCat && ch.Position >= pos {
			pos = ch.Position + 1024
		}
	}
	d := ports.ChannelDetail{
		ID: in.ChannelID, CommunityID: in.CommunityID, CategoryID: in.CategoryID,
		Name: in.Name, Slug: in.Slug, ChannelType: in.ChannelType, Visibility: in.Visibility,
		Topic: in.Topic, Position: pos, SlowmodeSeconds: in.SlowmodeSeconds, NSFW: in.NSFW,
		PermissionVersion: 1, State: "ACTIVE", Version: 1, UpdatedAt: in.Now,
	}
	m.channels[in.ChannelID] = d
	m.channelSlugs[key] = in.ChannelID
	h := m.headers[in.CommunityID]
	h.PolicyVersion++
	m.headers[in.CommunityID] = h
	return d, nil
}

func (m *memRepo) GetChannelDetail(_ context.Context, channelID uuid.UUID) (ports.ChannelDetail, error) {
	ch, ok := m.channels[channelID]
	if !ok || ch.State == "DELETED" {
		return ports.ChannelDetail{}, postgres.ErrNotFound
	}
	return ch, nil
}

func (m *memRepo) PatchChannel(_ context.Context, in ports.PatchChannelInput) (ports.ChannelDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[in.ChannelID]
	if !ok || ch.State == "DELETED" {
		return ports.ChannelDetail{}, postgres.ErrNotFound
	}
	if ch.Version != in.ExpectedVersion {
		return ports.ChannelDetail{}, postgres.ErrVersionConflict
	}
	if in.Name != nil {
		ch.Name = *in.Name
	}
	if in.ClearTopic {
		ch.Topic = nil
	} else if in.Topic != nil {
		ch.Topic = in.Topic
	}
	if in.ClearSlowmode {
		ch.SlowmodeSeconds = nil
	} else if in.SlowmodeSeconds != nil {
		ch.SlowmodeSeconds = in.SlowmodeSeconds
	}
	if in.NSFW != nil {
		ch.NSFW = *in.NSFW
	}
	if in.Visibility != nil && *in.Visibility != ch.Visibility {
		ch.Visibility = *in.Visibility
		ch.PermissionVersion++
	}
	if in.ClearRetention {
		ch.RetentionDays = nil
	} else if in.RetentionDays != nil {
		ch.RetentionDays = in.RetentionDays
	}
	ch.Version++
	ch.UpdatedAt = in.Now
	m.channels[in.ChannelID] = ch
	h := m.headers[ch.CommunityID]
	h.PolicyVersion++
	m.headers[ch.CommunityID] = h
	return ch, nil
}

func (m *memRepo) MoveChannel(_ context.Context, in ports.MoveChannelInput) (ports.ChannelDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[in.ChannelID]
	if !ok || ch.State == "DELETED" {
		return ports.ChannelDetail{}, postgres.ErrNotFound
	}
	if ch.Version != in.ExpectedVersion {
		return ports.ChannelDetail{}, postgres.ErrVersionConflict
	}
	if in.ClearCategory {
		ch.CategoryID = nil
	} else if in.SetCategory {
		ch.CategoryID = in.CategoryID
	}
	if in.BeforeID != nil || in.AfterID != nil {
		ch.Position += 0.5
	}
	ch.Version++
	ch.UpdatedAt = in.Now
	m.channels[in.ChannelID] = ch
	h := m.headers[ch.CommunityID]
	h.PolicyVersion++
	m.headers[ch.CommunityID] = h
	return ch, nil
}

func (m *memRepo) LookupChannelMeta(_ context.Context, channelID uuid.UUID) (uuid.UUID, string, int64, error) {
	ch, ok := m.channels[channelID]
	if !ok {
		return uuid.Nil, "", 0, postgres.ErrNotFound
	}
	return ch.CommunityID, ch.State, ch.Version, nil
}

func (m *memRepo) ArchiveChannel(_ context.Context, in ports.ChannelLifecycleInput) (bool, ports.ChannelDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[in.ChannelID]
	if !ok || ch.State == "DELETED" {
		return false, ports.ChannelDetail{}, postgres.ErrNotFound
	}
	if ch.State == "ARCHIVED" {
		return true, ch, nil
	}
	if ch.Version != in.ExpectedVersion {
		return false, ports.ChannelDetail{}, postgres.ErrVersionConflict
	}
	ch.State = "ARCHIVED"
	ch.Version++
	ch.UpdatedAt = in.Now
	m.channels[in.ChannelID] = ch
	h := m.headers[ch.CommunityID]
	h.PolicyVersion++
	m.headers[ch.CommunityID] = h
	return false, ch, nil
}

func (m *memRepo) RestoreChannel(_ context.Context, in ports.ChannelLifecycleInput) (ports.ChannelDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[in.ChannelID]
	if !ok || ch.State == "DELETED" {
		return ports.ChannelDetail{}, postgres.ErrNotFound
	}
	if ch.State != "ARCHIVED" {
		return ports.ChannelDetail{}, postgres.ErrInvalidState
	}
	if ch.Version != in.ExpectedVersion {
		return ports.ChannelDetail{}, postgres.ErrVersionConflict
	}
	ch.State = "ACTIVE"
	ch.Version++
	ch.UpdatedAt = in.Now
	m.channels[in.ChannelID] = ch
	h := m.headers[ch.CommunityID]
	h.PolicyVersion++
	m.headers[ch.CommunityID] = h
	return ch, nil
}

func (m *memRepo) SoftDeleteChannel(_ context.Context, in ports.ChannelLifecycleInput) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[in.ChannelID]
	if !ok {
		return false, postgres.ErrNotFound
	}
	if ch.State == "DELETED" {
		return true, nil
	}
	if ch.Version != in.ExpectedVersion {
		return false, postgres.ErrVersionConflict
	}
	delete(m.channelSlugs, ch.CommunityID.String()+"|"+ch.Slug)
	ch.State = "DELETED"
	ch.Version++
	ch.UpdatedAt = in.Now
	m.channels[in.ChannelID] = ch
	h := m.headers[ch.CommunityID]
	h.PolicyVersion++
	m.headers[ch.CommunityID] = h
	return false, nil
}

func overrideKey(channelID uuid.UUID, pt string, principalID uuid.UUID) string {
	return channelID.String() + "|" + pt + "|" + principalID.String()
}

func (m *memRepo) ListChannelOverrides(_ context.Context, channelID uuid.UUID) ([]ports.ChannelOverrideRowDetail, error) {
	ch, ok := m.channels[channelID]
	if !ok || ch.State == "DELETED" {
		return nil, postgres.ErrNotFound
	}
	out := make([]ports.ChannelOverrideRowDetail, 0)
	prefix := channelID.String() + "|"
	for k, o := range m.overrides {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			out = append(out, o)
		}
	}
	return out, nil
}

func (m *memRepo) UpsertChannelOverride(_ context.Context, in ports.UpsertChannelOverrideInput) (ports.ChannelOverrideRowDetail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[in.ChannelID]
	if !ok || ch.State == "DELETED" {
		return ports.ChannelOverrideRowDetail{}, postgres.ErrNotFound
	}
	key := overrideKey(in.ChannelID, in.PrincipalType, in.PrincipalID)
	_, exists := m.overrides[key]
	if !exists {
		n := 0
		prefix := in.ChannelID.String() + "|"
		for k := range m.overrides {
			if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
				n++
			}
		}
		if n >= apperrors.MaxOverridesPerChannel {
			return ports.ChannelOverrideRowDetail{}, postgres.ErrQuotaExceeded
		}
	}
	if in.PrincipalType == "ROLE" {
		found := false
		for _, r := range m.roleRows[ch.CommunityID] {
			if r.ID == in.PrincipalID {
				found = true
				break
			}
		}
		if !found {
			return ports.ChannelOverrideRowDetail{}, postgres.ErrNotFound
		}
	}
	if in.PrincipalType == "MEMBER" {
		found := false
		for _, mem := range m.memberships {
			if mem.ID == in.PrincipalID && mem.Status == "ACTIVE" {
				found = true
				break
			}
		}
		if !found {
			return ports.ChannelOverrideRowDetail{}, postgres.ErrNotFound
		}
	}
	row := ports.ChannelOverrideRowDetail{
		ID: in.OverrideID, ChannelID: in.ChannelID, CommunityID: ch.CommunityID,
		PrincipalType: in.PrincipalType, PrincipalID: in.PrincipalID,
		AllowBits: in.AllowBits, DenyBits: in.DenyBits, Version: 1, UpdatedAt: in.Now,
	}
	if old, ok := m.overrides[key]; ok {
		row.ID = old.ID
		row.Version = old.Version + 1
	}
	m.overrides[key] = row
	ch.PermissionVersion++
	ch.Version++
	m.channels[in.ChannelID] = ch
	h := m.headers[ch.CommunityID]
	h.PolicyVersion++
	m.headers[ch.CommunityID] = h
	return row, nil
}

func (m *memRepo) DeleteChannelOverride(_ context.Context, in ports.DeleteChannelOverrideInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch, ok := m.channels[in.ChannelID]
	if !ok || ch.State == "DELETED" {
		return postgres.ErrNotFound
	}
	key := overrideKey(in.ChannelID, in.PrincipalType, in.PrincipalID)
	if _, ok := m.overrides[key]; !ok {
		return postgres.ErrNotFound
	}
	delete(m.overrides, key)
	ch.PermissionVersion++
	ch.Version++
	m.channels[in.ChannelID] = ch
	h := m.headers[ch.CommunityID]
	h.PolicyVersion++
	m.headers[ch.CommunityID] = h
	return nil
}

func (m *memRepo) CountActiveInvites(_ context.Context, communityID uuid.UUID) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	now := time.Now().UTC()
	for _, inv := range m.invites {
		if inv.CommunityID != communityID || inv.State != "ACTIVE" {
			continue
		}
		if inv.ExpiresAt != nil && !inv.ExpiresAt.After(now) {
			continue
		}
		n++
	}
	return n, nil
}

func (m *memRepo) CreateInvite(_ context.Context, in ports.CreateInviteInput) (ports.InviteRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	row := ports.InviteRow{
		ID: in.ID, CommunityID: in.CommunityID, CodePrefix: in.CodePrefix,
		CreatedByUserID: in.CreatedByUserID, ChannelID: in.ChannelID,
		ExpiresAt: in.ExpiresAt, MaxUses: in.MaxUses, UsedCount: 0,
		State: "ACTIVE", RequireApproval: in.RequireApproval,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	m.invites[in.ID] = row
	m.inviteHashes[fmt.Sprintf("%x", in.CodeHash)] = in.ID
	return row, nil
}

func (m *memRepo) ListActiveInvites(_ context.Context, communityID uuid.UUID, createdBy *uuid.UUID) ([]ports.InviteRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	var out []ports.InviteRow
	for _, inv := range m.invites {
		if inv.CommunityID != communityID || inv.State != "ACTIVE" {
			continue
		}
		if inv.ExpiresAt != nil && !inv.ExpiresAt.After(now) {
			continue
		}
		if createdBy != nil && inv.CreatedByUserID != *createdBy {
			continue
		}
		out = append(out, inv)
	}
	return out, nil
}

func (m *memRepo) GetInviteByID(_ context.Context, communityID, inviteID uuid.UUID) (ports.InviteRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.invites[inviteID]
	if !ok || inv.CommunityID != communityID {
		return ports.InviteRow{}, postgres.ErrNotFound
	}
	return inv, nil
}

func (m *memRepo) RevokeInvite(_ context.Context, in ports.RevokeInviteInput) (ports.InviteRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.invites[in.InviteID]
	if !ok || inv.CommunityID != in.CommunityID {
		return ports.InviteRow{}, postgres.ErrNotFound
	}
	if inv.Version != in.ExpectedVersion || inv.State != "ACTIVE" {
		return ports.InviteRow{}, postgres.ErrVersionConflict
	}
	inv.State = "REVOKED"
	inv.Version++
	inv.UpdatedAt = in.Now
	m.invites[in.InviteID] = inv
	return inv, nil
}

func (m *memRepo) GetInviteByCodeHash(_ context.Context, codeHash []byte) (ports.InviteRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.inviteHashes[fmt.Sprintf("%x", codeHash)]
	if !ok {
		return ports.InviteRow{}, postgres.ErrInviteInvalid
	}
	return m.invites[id], nil
}

func (m *memRepo) GetInvitePreview(_ context.Context, codeHash []byte) (ports.InvitePreview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.inviteHashes[fmt.Sprintf("%x", codeHash)]
	if !ok {
		return ports.InvitePreview{}, postgres.ErrInviteInvalid
	}
	inv := m.invites[id]
	now := time.Now().UTC()
	if inv.State != "ACTIVE" || (inv.ExpiresAt != nil && !inv.ExpiresAt.After(now)) {
		return ports.InvitePreview{}, postgres.ErrInviteInvalid
	}
	if inv.MaxUses != nil && inv.UsedCount >= *inv.MaxUses {
		return ports.InvitePreview{}, postgres.ErrInviteInvalid
	}
	h, ok := m.headers[inv.CommunityID]
	if !ok || h.State != "ACTIVE" {
		return ports.InvitePreview{}, postgres.ErrInviteInvalid
	}
	return ports.InvitePreview{
		InviteID: inv.ID, CommunityID: inv.CommunityID, Name: h.Name, Slug: h.Slug,
		IconObjectKey: h.IconObjectKey, MemberCount: h.MemberCount,
		Visibility: h.Visibility, JoinPolicy: h.JoinPolicy,
		RequireApproval: inv.RequireApproval, ChannelID: inv.ChannelID,
		ExpiresAt: inv.ExpiresAt, MaxUses: inv.MaxUses, UsedCount: inv.UsedCount,
	}, nil
}

func (m *memRepo) RedeemInvite(_ context.Context, in ports.RedeemInviteInput) (ports.RedeemInviteResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.invites[in.InviteID]
	if !ok || inv.State != "ACTIVE" {
		return ports.RedeemInviteResult{}, postgres.ErrInviteInvalid
	}
	now := in.Now
	if inv.ExpiresAt != nil && !inv.ExpiresAt.After(now) {
		return ports.RedeemInviteResult{}, postgres.ErrInviteInvalid
	}
	if inv.MaxUses != nil && inv.UsedCount >= *inv.MaxUses {
		return ports.RedeemInviteResult{}, postgres.ErrInviteExhausted
	}
	for _, red := range m.redemptions {
		if red.InviteID == in.InviteID && red.RedeemerUserID == in.UserID {
			key := in.CommunityID.String() + "|" + in.UserID.String()
			mem := m.memberships[key]
			h := m.headers[in.CommunityID]
			return ports.RedeemInviteResult{
				MembershipID: mem.ID, Status: mem.Status, MemberCount: h.MemberCount, Created: false,
			}, nil
		}
	}
	inv.UsedCount++
	m.invites[in.InviteID] = inv

	key := in.CommunityID.String() + "|" + in.UserID.String()
	if mem, ok := m.memberships[key]; ok && (mem.Status == "ACTIVE" || mem.Status == "PENDING") {
		m.redemptions = append(m.redemptions, ports.InviteRedemptionRow{
			ID: in.RedemptionID, InviteID: in.InviteID, RedeemerUserID: in.UserID,
			MembershipID: &mem.ID, RedeemedAt: now, Result: "ACCEPTED",
		})
		h := m.headers[in.CommunityID]
		return ports.RedeemInviteResult{
			MembershipID: mem.ID, Status: mem.Status, MemberCount: h.MemberCount, Created: false,
		}, nil
	}
	if m.banned[key] {
		return ports.RedeemInviteResult{}, postgres.ErrBanned
	}
	mid := in.MembershipID
	status := in.TargetStatus
	m.memberships[key] = ports.MembershipProbe{ID: mid, Status: status, Found: true}
	m.memberRows[key] = ports.MemberListRow{ID: mid, UserID: in.UserID, JoinedAt: now}
	h := m.headers[in.CommunityID]
	if status == "ACTIVE" {
		h.MemberCount++
		m.headers[in.CommunityID] = h
	}
	m.redemptions = append(m.redemptions, ports.InviteRedemptionRow{
		ID: in.RedemptionID, InviteID: in.InviteID, RedeemerUserID: in.UserID,
		MembershipID: &mid, RedeemedAt: now, Result: "ACCEPTED",
	})
	return ports.RedeemInviteResult{
		MembershipID: mid, Status: status, MemberCount: h.MemberCount, Created: true,
	}, nil
}

func (m *memRepo) ListInviteRedemptions(_ context.Context, communityID, inviteID uuid.UUID, _ *ports.InviteRedemptionCursor, limit int) ([]ports.InviteRedemptionRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.invites[inviteID]
	if !ok || inv.CommunityID != communityID {
		return nil, postgres.ErrNotFound
	}
	var out []ports.InviteRedemptionRow
	for _, red := range m.redemptions {
		if red.InviteID == inviteID {
			out = append(out, red)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memRepo) CreateOwnershipTransfer(_ context.Context, in ports.CreateOwnershipTransferInput) (ports.OwnershipTransferRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if tid, ok := m.transfersByReq[in.RequestID]; ok {
		return m.transfers[tid], nil
	}
	for _, tr := range m.transfers {
		if tr.CommunityID == in.CommunityID && tr.State == "PENDING" {
			return ports.OwnershipTransferRow{}, postgres.ErrTransferPending
		}
	}
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	row := ports.OwnershipTransferRow{
		ID: in.ID, CommunityID: in.CommunityID, FromUserID: in.FromUserID, ToUserID: in.ToUserID,
		State: "PENDING", ExpiresAt: in.ExpiresAt, RequestID: in.RequestID,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	m.transfers[in.ID] = row
	m.transfersByReq[in.RequestID] = in.ID
	return row, nil
}

func (m *memRepo) GetPendingOwnershipTransfer(_ context.Context, communityID uuid.UUID) (ports.OwnershipTransferRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	for id, tr := range m.transfers {
		if tr.CommunityID != communityID || tr.State != "PENDING" {
			continue
		}
		if !tr.ExpiresAt.After(now) {
			tr.State = "EXPIRED"
			tr.Version++
			m.transfers[id] = tr
			continue
		}
		return tr, nil
	}
	return ports.OwnershipTransferRow{}, postgres.ErrNotFound
}

func (m *memRepo) GetOwnershipTransferByID(_ context.Context, transferID uuid.UUID) (ports.OwnershipTransferRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tr, ok := m.transfers[transferID]
	if !ok {
		return ports.OwnershipTransferRow{}, postgres.ErrNotFound
	}
	return tr, nil
}

func (m *memRepo) AcceptOwnershipTransfer(_ context.Context, in ports.AcceptOwnershipTransferInput) (ports.AcceptOwnershipTransferResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tr, ok := m.transfers[in.TransferID]
	if !ok {
		return ports.AcceptOwnershipTransferResult{}, postgres.ErrNotFound
	}
	if tr.ToUserID != in.ActorUserID || tr.State != "PENDING" {
		return ports.AcceptOwnershipTransferResult{}, postgres.ErrTransferInvalid
	}
	if tr.Version != in.ExpectedVersion {
		return ports.AcceptOwnershipTransferResult{}, postgres.ErrVersionConflict
	}
	if !tr.ExpiresAt.After(in.Now) {
		return ports.AcceptOwnershipTransferResult{}, postgres.ErrTransferInvalid
	}
	now := in.Now
	accepted := now
	tr.State = "ACCEPTED"
	tr.AcceptedAt = &accepted
	tr.Version++
	tr.UpdatedAt = now
	m.transfers[in.TransferID] = tr
	h, ok := m.headers[tr.CommunityID]
	if !ok || h.OwnerUserID != tr.FromUserID {
		return ports.AcceptOwnershipTransferResult{}, postgres.ErrInvalidState
	}
	h.OwnerUserID = tr.ToUserID
	h.PolicyVersion++
	h.Version++
	h.UpdatedAt = now
	m.headers[tr.CommunityID] = h
	m.ownedCount[tr.FromUserID]--
	m.ownedCount[tr.ToUserID]++
	m.auditLog = append(m.auditLog, ports.AuditLogRow{
		ID: in.AuditID, CommunityID: tr.CommunityID, ResourceType: "COMMUNITY",
		ResourceID: tr.CommunityID, ActorUserID: in.ActorUserID,
		Action: "community.ownership_transferred", PolicyVersion: h.PolicyVersion, CreatedAt: now,
	})
	return ports.AcceptOwnershipTransferResult{Transfer: tr, Header: h}, nil
}

func (m *memRepo) CancelOwnershipTransfer(_ context.Context, in ports.CancelOwnershipTransferInput) (ports.OwnershipTransferRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tr, ok := m.transfers[in.TransferID]
	if !ok || tr.CommunityID != in.CommunityID {
		return ports.OwnershipTransferRow{}, postgres.ErrNotFound
	}
	if tr.State != "PENDING" {
		return ports.OwnershipTransferRow{}, postgres.ErrTransferInvalid
	}
	if tr.Version != in.ExpectedVersion {
		return ports.OwnershipTransferRow{}, postgres.ErrVersionConflict
	}
	tr.State = "CANCELLED"
	tr.Version++
	tr.UpdatedAt = in.Now
	m.transfers[in.TransferID] = tr
	return tr, nil
}

func (m *memRepo) ListAuditLog(_ context.Context, communityID uuid.UUID, resourceType *string, _ *ports.AuditLogCursor, limit int) ([]ports.AuditLogRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []ports.AuditLogRow
	for _, row := range m.auditLog {
		if row.CommunityID != communityID {
			continue
		}
		if resourceType != nil && *resourceType != "" && row.ResourceType != *resourceType {
			continue
		}
		out = append(out, row)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ensure json import used in compile (decoder in mux tests).
var _ = json.Marshal
