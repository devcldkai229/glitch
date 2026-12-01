package unit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/identity/internal/application/avatar"
	"github.com/devcldkai229/glitch/services/identity/internal/application/completeonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getpreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getuserstatus"
	"github.com/devcldkai229/glitch/services/identity/internal/application/handleavailability"
	"github.com/devcldkai229/glitch/services/identity/internal/application/interests"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listsessions"
	"github.com/devcldkai229/glitch/services/identity/internal/application/provision"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebatch"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebyoidc"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/unblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updatepreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updateprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

type memProfileRepo struct {
	byOIDC map[string]userprofile.Profile
}

func (m *memProfileRepo) key(iss, sub string) string { return iss + "|" + sub }

func (m *memProfileRepo) FindByOIDC(_ context.Context, issuer, subject string) (userprofile.Profile, error) {
	p, ok := m.byOIDC[m.key(issuer, subject)]
	if !ok {
		return userprofile.Profile{}, postgres.ErrNotFound
	}
	return p, nil
}
func (m *memProfileRepo) FindByOIDCProjected(ctx context.Context, issuer, subject string) (userprofile.Profile, error) {
	return m.FindByOIDC(ctx, issuer, subject)
}
func (m *memProfileRepo) FindByID(_ context.Context, id uuid.UUID) (userprofile.Profile, error) {
	for _, p := range m.byOIDC {
		if p.ID == id {
			return p, nil
		}
	}
	return userprofile.Profile{}, postgres.ErrNotFound
}
func (m *memProfileRepo) FindByIDProjected(ctx context.Context, id uuid.UUID) (userprofile.Profile, error) {
	p, err := m.FindByID(ctx, id)
	if err != nil {
		return userprofile.Profile{}, err
	}
	if p.DeletedAt != nil {
		return userprofile.Profile{}, postgres.ErrNotFound
	}
	return p, nil
}
func (m *memProfileRepo) FindByIDsProjected(ctx context.Context, ids []uuid.UUID) ([]userprofile.Profile, error) {
	out := make([]userprofile.Profile, 0, len(ids))
	for _, id := range ids {
		p, err := m.FindByIDProjected(ctx, id)
		if err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}
func (m *memProfileRepo) FindByIDsInternal(ctx context.Context, ids []uuid.UUID) ([]userprofile.Profile, error) {
	out := make([]userprofile.Profile, 0, len(ids))
	for _, id := range ids {
		p, err := m.FindByID(ctx, id)
		if err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}
func (m *memProfileRepo) FindByHandleNormalized(_ context.Context, handleNormalized string) (userprofile.Profile, error) {
	for _, p := range m.byOIDC {
		if p.HandleNormalized == handleNormalized && p.DeletedAt == nil {
			return p, nil
		}
	}
	return userprofile.Profile{}, postgres.ErrNotFound
}
func (m *memProfileRepo) Create(_ context.Context, p userprofile.Profile) error {
	m.byOIDC[m.key(p.OIDCIssuer, p.OIDCSubject)] = p
	return nil
}
func (m *memProfileRepo) Update(_ context.Context, p userprofile.Profile) error {
	m.byOIDC[m.key(p.OIDCIssuer, p.OIDCSubject)] = p
	return nil
}
func (m *memProfileRepo) UpdateIfVersion(_ context.Context, p userprofile.Profile, expected int64) (bool, error) {
	for k, v := range m.byOIDC {
		if v.ID == p.ID {
			if v.Version != expected {
				return false, nil
			}
			m.byOIDC[k] = p
			return true, nil
		}
	}
	return false, nil
}
func (m *memProfileRepo) FindStatusByID(ctx context.Context, id uuid.UUID) (userprofile.Profile, error) {
	return m.FindByID(ctx, id)
}
func (m *memProfileRepo) HandleExists(_ context.Context, handleNormalized string) (bool, error) {
	for _, p := range m.byOIDC {
		if p.HandleNormalized == handleNormalized && p.DeletedAt == nil {
			return true, nil
		}
	}
	return false, nil
}
func (m *memProfileRepo) HandleExistsExcept(_ context.Context, norm string, except uuid.UUID) (bool, error) {
	for _, p := range m.byOIDC {
		if p.HandleNormalized == norm && p.ID != except && p.DeletedAt == nil {
			return true, nil
		}
	}
	return false, nil
}

type memInterestRepo struct {
	catalog map[string]userprofile.TopicCatalogEntry
	byUser  map[uuid.UUID][]userprofile.TopicInterest
}

func (m *memInterestRepo) ListActiveTopics(context.Context) ([]userprofile.TopicCatalogEntry, error) {
	out := make([]userprofile.TopicCatalogEntry, 0, len(m.catalog))
	for _, e := range m.catalog {
		if e.Active {
			out = append(out, e)
		}
	}
	return out, nil
}
func (m *memInterestRepo) ActiveTopicKeys(_ context.Context, keys []string) (map[string]struct{}, error) {
	out := map[string]struct{}{}
	for _, k := range keys {
		if e, ok := m.catalog[k]; ok && e.Active {
			out[k] = struct{}{}
		}
	}
	return out, nil
}
func (m *memInterestRepo) ListExplicitByUser(_ context.Context, userID uuid.UUID) ([]userprofile.TopicInterest, error) {
	return m.byUser[userID], nil
}
func (m *memInterestRepo) ReplaceExplicit(_ context.Context, userID uuid.UUID, rows []userprofile.TopicInterest) error {
	m.byUser[userID] = rows
	return nil
}

type okVerifier struct{}

func (okVerifier) Verify(_ context.Context, raw string) (auth.Claims, error) {
	if raw == "" {
		return auth.Claims{}, auth.ErrMissingToken
	}
	return auth.Claims{Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1", ClientID: "client"}, nil
}

func putProfile(repo *memProfileRepo, subject, handle string) userprofile.Profile {
	now := time.Now().UTC()
	style := userprofile.DiceBearStyleAllowlist
	seed := "aurora"
	p := userprofile.Profile{
		ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: subject,
		Handle: handle, HandleNormalized: handle, DisplayName: handle,
		AvatarKind: userprofile.AvatarKindDicebear, AvatarStyle: &style, AvatarSeed: &seed,
		Status: userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	_ = repo.Create(context.Background(), p)
	return p
}

func onboardingMux(repo ports.ProfileRepository, interestsRepo ports.InterestRepository) http.Handler {
	return onboardingMuxWithPrefs(repo, interestsRepo, newMemPrefs())
}

func onboardingMuxWithPrefs(repo ports.ProfileRepository, interestsRepo ports.InterestRepository, prefs ports.PreferencesRepository) http.Handler {
	return onboardingMuxFull(repo, interestsRepo, prefs, newMemBlocks(), newMemSessions(), newMemDeletions())
}

func onboardingMuxFull(
	repo ports.ProfileRepository,
	interestsRepo ports.InterestRepository,
	prefs ports.PreferencesRepository,
	blocks ports.BlockRepository,
	sessions ports.SessionAuditRepository,
	deletions ports.DeletionRequestRepository,
) http.Handler {
	return onboardingMuxWithStore(repo, interestsRepo, prefs, blocks, sessions, deletions, nil)
}

func onboardingMuxWithStore(
	repo ports.ProfileRepository,
	interestsRepo ports.InterestRepository,
	prefs ports.PreferencesRepository,
	blocks ports.BlockRepository,
	sessions ports.SessionAuditRepository,
	deletions ports.DeletionRequestRepository,
	store ports.ObjectStore,
) http.Handler {
	syncH := &syncprofile.Handler{Repo: repo, Preferences: prefs}
	deps := httpapi.Deps{
		Verifier:           okVerifier{},
		InternalKey:        "test-internal-key",
		GetMe:              &getme.Handler{Repo: repo, Sync: syncH},
		Sync:               syncH,
		Provision:          &provision.Handler{Sync: syncH},
		GetProfile:         &getprofile.Handler{Repo: repo},
		HandleAvailability: &handleavailability.Handler{Repo: repo},
		Register:           &register.Handler{Pool: &stubPool{}},
		Verify:             &verifyemail.Handler{Pool: &stubPool{}},
		Resend:             &resendverification.Handler{Pool: &stubPool{}},
		UpdateProfile:      &updateprofile.Handler{Repo: repo},
		GetPreferences:     &getpreferences.Handler{Profiles: repo, Preferences: prefs},
		UpdatePreferences:  &updatepreferences.Handler{Profiles: repo, Preferences: prefs, PrivacyPolicyVersion: "test-policy"},
		CreateBlock:        &createblock.Handler{Profiles: repo, Blocks: blocks},
		ListBlocks:         &listblocks.Handler{Profiles: repo, Blocks: blocks},
		Unblock:            &unblock.Handler{Profiles: repo, Blocks: blocks},
		ListSessions:       &listsessions.Handler{Profiles: repo, Sessions: sessions},
		RequestDeletion:    &requestdeletion.Handler{Profiles: repo, Deletions: deletions, GraceDays: 30},
		GetDeletion:        &getdeletion.Handler{Profiles: repo, Deletions: deletions},
		ResolveBatch:       &resolvebatch.Handler{Profiles: repo},
		ResolveByOIDC:      &resolvebyoidc.Handler{Profiles: repo},
		GetUserStatus:      &getuserstatus.Handler{Profiles: repo},
		ListTopics:         &interests.ListTopicsHandler{Interests: interestsRepo},
		GetInterests:       &interests.GetHandler{Profiles: repo, Interests: interestsRepo},
		PutInterests:       &interests.PutHandler{Profiles: repo, Interests: interestsRepo},
		GetOnboarding:      &getonboarding.Handler{Profiles: repo, Interests: interestsRepo},
		CompleteOnboarding: &completeonboarding.Handler{Repo: repo},
		AvatarDiceBear:     &avatar.DiceBearHandler{Profiles: repo},
	}
	if store != nil {
		deps.AvatarIntent = &avatar.IntentHandler{Profiles: repo, Store: store}
		deps.AvatarComplete = &avatar.CompleteHandler{Profiles: repo, Store: store}
		deps.AvatarAccess = &avatar.AccessHandler{Profiles: repo, Store: store}
	}
	return httpapi.NewMux(deps)
}

func TestProtectedMeRequiresAuth(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	onboardingMux(repo, ir).ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestPatchMeHandleTaken(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	putProfile(repo, "sub-2", "bob")
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/me", strings.NewReader(`{"handle":"bob"}`))
	req.Header.Set("Authorization", "Bearer tok")
	onboardingMux(repo, ir).ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestPutInterestsUnknownTopic(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	ir := &memInterestRepo{
		catalog: map[string]userprofile.TopicCatalogEntry{
			"tech": {TopicKey: "tech", Label: "Technology", Active: true},
		},
		byUser: map[uuid.UUID][]userprofile.TopicInterest{},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/me/interests", strings.NewReader(`{"topic_keys":["tech","nope"]}`))
	req.Header.Set("Authorization", "Bearer tok")
	onboardingMux(repo, ir).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestPutInterestsOK(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	ir := &memInterestRepo{
		catalog: map[string]userprofile.TopicCatalogEntry{
			"tech":   {TopicKey: "tech", Label: "Technology", Active: true},
			"gaming": {TopicKey: "gaming", Label: "Gaming", Active: true},
		},
		byUser: map[uuid.UUID][]userprofile.TopicInterest{},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/me/interests", strings.NewReader(`{"topic_keys":["tech","gaming","tech"]}`))
	req.Header.Set("Authorization", "Bearer tok")
	onboardingMux(repo, ir).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	keys, _ := body["topic_keys"].([]any)
	if len(keys) != 2 {
		t.Fatalf("keys=%v want deduped 2", keys)
	}
}

func TestCompleteOnboardingIdempotent(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}

	for i := 0; i < 2; i++ {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/me/onboarding/complete", nil)
		req.Header.Set("Authorization", "Bearer tok")
		onboardingMux(repo, ir).ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("pass %d status=%d body=%s", i, rr.Code, rr.Body.String())
		}
		var body map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &body)
		if body["onboarding_completed_at"] == nil {
			t.Fatal("expected onboarding_completed_at")
		}
	}
}

func TestS3RejectsAWSEndpoint(t *testing.T) {
	t.Parallel()
	_, err := s3store.New(s3store.Config{
		Endpoint:        "https://s3.ap-southeast-1.amazonaws.com",
		PresignEndpoint: "https://s3.ap-southeast-1.amazonaws.com",
		Bucket:          "glitch-local-assets",
		Region:          "ap-southeast-1",
	})
	if err == nil {
		t.Fatal("expected reject real AWS endpoint")
	}
}

func TestS3AcceptsLocalstack(t *testing.T) {
	t.Parallel()
	_, err := s3store.New(s3store.Config{
		Endpoint:        "http://127.0.0.1:4566",
		PresignEndpoint: "http://localhost:4566",
		Bucket:          "glitch-local-assets",
		Region:          "ap-southeast-1",
		AccessKeyID:     "test",
		SecretAccessKey: "test",
	})
	if err != nil {
		t.Fatalf("localstack config: %v", err)
	}
}
