package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getpreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updatepreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

type memPrefsRepo struct {
	mu       sync.Mutex
	byUser   map[uuid.UUID]userprofile.Preferences
	outbox   []ports.ConsentOutboxPayload
	failNext error
}

func newMemPrefs() *memPrefsRepo {
	return &memPrefsRepo{byUser: map[uuid.UUID]userprofile.Preferences{}}
}

func (m *memPrefsRepo) FindByUserID(_ context.Context, userID uuid.UUID) (userprofile.Preferences, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.byUser[userID]
	if !ok {
		return userprofile.Preferences{}, postgres.ErrNotFound
	}
	return p, nil
}

func (m *memPrefsRepo) CreateDefaults(_ context.Context, userID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byUser[userID]; ok {
		return nil
	}
	m.byUser[userID] = userprofile.DefaultPreferences(uuid.Must(uuid.NewV7()), userID, time.Now().UTC())
	return nil
}

func (m *memPrefsRepo) UpdateIfVersion(_ context.Context, p userprofile.Preferences, expected int64, consent *ports.ConsentOutboxPayload) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failNext != nil {
		err := m.failNext
		m.failNext = nil
		return false, err
	}
	cur, ok := m.byUser[p.UserID]
	if !ok || cur.Version != expected {
		return false, nil
	}
	m.byUser[p.UserID] = p
	if consent != nil {
		m.outbox = append(m.outbox, *consent)
	}
	return true, nil
}

func TestGetPreferences_Defaults(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	p := putProfile(repo, "sub-1", "alice")
	prefs := newMemPrefs()
	h := &getpreferences.Handler{Profiles: repo, Preferences: prefs}
	out, err := h.Handle(context.Background(), getpreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.UserID != p.ID || out.AllowBehaviorTracking || out.AllowModelTraining {
		t.Fatalf("defaults=%+v", out)
	}
	if out.Version != 1 {
		t.Fatalf("version=%d", out.Version)
	}
}

func TestUpdatePreferences_PartialAndFalse(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	prefs := newMemPrefs()
	getH := &getpreferences.Handler{Profiles: repo, Preferences: prefs}
	cur, _ := getH.Handle(context.Background(), getpreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
	})
	f := false
	h := &updatepreferences.Handler{
		Profiles: repo, Preferences: prefs, PrivacyPolicyVersion: "2026-01-01",
	}
	out, err := h.Handle(context.Background(), updatepreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
		Version: cur.Version, AllowMentions: &f,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.AllowMentions {
		t.Fatal("explicit false must stick")
	}
	if !out.NotifyPush {
		t.Fatal("omitted notify_push must stay true")
	}
	if out.AllowModelTraining {
		t.Fatal("training must remain false")
	}
}

func TestUpdatePreferences_InvalidSafetyAndDigest(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	prefs := newMemPrefs()
	getH := &getpreferences.Handler{Profiles: repo, Preferences: prefs}
	cur, _ := getH.Handle(context.Background(), getpreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
	})
	h := &updatepreferences.Handler{Profiles: repo, Preferences: prefs, PrivacyPolicyVersion: "p1"}
	bad := int16(9)
	_, err := h.Handle(context.Background(), updatepreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
		Version: cur.Version, SafetyFilterLevel: &bad,
	})
	if !errors.Is(err, updatepreferences.ErrInvalidInput) {
		t.Fatalf("err=%v", err)
	}
	d := "HOURLY"
	_, err = h.Handle(context.Background(), updatepreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
		Version: cur.Version, DigestFrequency: &d,
	})
	if !errors.Is(err, updatepreferences.ErrInvalidInput) {
		t.Fatalf("err=%v", err)
	}
}

func TestUpdatePreferences_StaleVersion(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	prefs := newMemPrefs()
	getH := &getpreferences.Handler{Profiles: repo, Preferences: prefs}
	_, _ = getH.Handle(context.Background(), getpreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
	})
	h := &updatepreferences.Handler{Profiles: repo, Preferences: prefs, PrivacyPolicyVersion: "p1"}
	tTrue := true
	_, err := h.Handle(context.Background(), updatepreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
		Version: 99, AllowDM: &tTrue,
	})
	if !errors.Is(err, updatepreferences.ErrConflict) {
		t.Fatalf("err=%v", err)
	}
}

func TestUpdatePreferences_ConsentOptInOutbox(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	prefs := newMemPrefs()
	getH := &getpreferences.Handler{Profiles: repo, Preferences: prefs}
	cur, _ := getH.Handle(context.Background(), getpreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
	})
	h := &updatepreferences.Handler{Profiles: repo, Preferences: prefs, PrivacyPolicyVersion: "pol-v2"}
	on := true
	out, err := h.Handle(context.Background(), updatepreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
		Version: cur.Version, AllowBehaviorTracking: &on,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.PrivacyPolicyVersion == nil || *out.PrivacyPolicyVersion != "pol-v2" || out.ConsentUpdatedAt == nil {
		t.Fatalf("consent stamp missing: %+v", out)
	}
	if len(prefs.outbox) != 1 || !prefs.outbox[0].AllowBehaviorTracking {
		t.Fatalf("outbox=%v", prefs.outbox)
	}
}

func TestUpdatePreferences_CrossUserIsolation(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	a := putProfile(repo, "sub-1", "alice")
	b := putProfile(repo, "other", "bob")
	prefs := newMemPrefs()
	_ = prefs.CreateDefaults(context.Background(), a.ID)
	_ = prefs.CreateDefaults(context.Background(), b.ID)
	pa, _ := prefs.FindByUserID(context.Background(), a.ID)
	on := true
	h := &updatepreferences.Handler{Profiles: repo, Preferences: prefs, PrivacyPolicyVersion: "p"}
	_, err := h.Handle(context.Background(), updatepreferences.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
		Version: pa.Version, AllowDiscovery: &on,
	})
	if err != nil {
		t.Fatal(err)
	}
	pb, _ := prefs.FindByUserID(context.Background(), b.ID)
	if pb.AllowDiscovery {
		t.Fatal("bob must not change")
	}
}

func TestHTTP_PreferencesUnauthorizedAndPatch(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}
	prefs := newMemPrefs()
	mux := onboardingMuxWithPrefs(repo, ir, prefs)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/me/preferences", nil)
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/me/preferences", nil)
	req.Header.Set("Authorization", "Bearer tok")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	ver := int64(body["version"].(float64))

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/me/preferences", strings.NewReader(
		`{"version":`+strconv.FormatInt(ver, 10)+`,"allow_dm":true,"allow_model_training":false}`,
	))
	req.Header.Set("Authorization", "Bearer tok")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("patch status=%d body=%s", rr.Code, rr.Body.String())
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	if body["allow_dm"] != true || body["allow_model_training"] != false {
		t.Fatalf("body=%v", body)
	}
}
