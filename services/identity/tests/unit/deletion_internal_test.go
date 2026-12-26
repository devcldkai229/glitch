package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getuserstatus"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebatch"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

type memDeletions struct {
	mu       sync.Mutex
	byKey    map[string]accountdeletion.Request
	open     map[uuid.UUID]accountdeletion.Request
	outbox   []ports.DeletionRequestedPayload
	failTX   bool
	profiles *memProfileRepo
}

func newMemDeletions() *memDeletions {
	return &memDeletions{
		byKey: map[string]accountdeletion.Request{},
		open:  map[uuid.UUID]accountdeletion.Request{},
	}
}

func delKey(userID, key uuid.UUID) string { return userID.String() + "|" + key.String() }

func (m *memDeletions) FindByUserAndKey(_ context.Context, userID, key uuid.UUID) (accountdeletion.Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.byKey[delKey(userID, key)]
	if !ok {
		return accountdeletion.Request{}, postgres.ErrNotFound
	}
	return r, nil
}

func (m *memDeletions) FindOpenByUser(_ context.Context, userID uuid.UUID) (accountdeletion.Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.open[userID]
	if !ok {
		return accountdeletion.Request{}, postgres.ErrNotFound
	}
	return r, nil
}

func (m *memDeletions) CreateOrGet(_ context.Context, req accountdeletion.Request, event *ports.DeletionRequestedPayload) (accountdeletion.Request, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failTX {
		return accountdeletion.Request{}, false, errors.New("forced tx failure")
	}
	k := delKey(req.UserID, req.IdempotencyKey)
	if existing, ok := m.byKey[k]; ok {
		return existing, false, nil
	}
	if _, ok := m.open[req.UserID]; ok {
		return accountdeletion.Request{}, false, postgres.ErrDeletionConflict
	}
	if m.profiles != nil {
		p, err := m.profiles.FindByID(context.Background(), req.UserID)
		if err != nil || p.Status != userprofile.UserStatusActive {
			return accountdeletion.Request{}, false, postgres.ErrDeletionIneligible
		}
		p.Status = userprofile.UserStatusDeletionPending
		now := req.UpdatedAt
		p.StatusChangedAt = &now
		p.UpdatedAt = now
		p.Version++
		_ = m.profiles.Update(context.Background(), p)
	}
	m.byKey[k] = req
	m.open[req.UserID] = req
	if event != nil {
		m.outbox = append(m.outbox, *event)
	}
	return req, true, nil
}

func (m *memDeletions) Cancel(_ context.Context, userID uuid.UUID, now time.Time) (accountdeletion.Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.open[userID]
	if !ok {
		return accountdeletion.Request{}, postgres.ErrNotFound
	}
	if !accountdeletion.CanTransition(r.State, accountdeletion.StateCancelled) {
		return accountdeletion.Request{}, postgres.ErrDeletionNotCancellable
	}
	r.State = accountdeletion.StateCancelled
	r.UpdatedAt = now
	r.Version++
	delete(m.open, userID)
	m.byKey[delKey(userID, r.IdempotencyKey)] = r
	if m.profiles != nil {
		if p, err := m.profiles.FindByID(context.Background(), userID); err == nil {
			p.Status = userprofile.UserStatusActive
			_ = m.profiles.Update(context.Background(), p)
		}
	}
	return r, nil
}

func TestCanTransition(t *testing.T) {
	t.Parallel()
	if !accountdeletion.CanTransition(accountdeletion.StateScheduled, accountdeletion.StateProcessing) {
		t.Fatal("scheduled→processing")
	}
	if accountdeletion.CanTransition(accountdeletion.StateCompleted, accountdeletion.StateScheduled) {
		t.Fatal("completed must be terminal")
	}
}

func TestRequestDeletion_IdempotentAndConflict(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	dels := newMemDeletions()
	dels.profiles = repo
	h := &requestdeletion.Handler{Profiles: repo, Deletions: dels, GraceDays: 30}
	key := uuid.Must(uuid.NewV7())

	r1, err := h.Handle(context.Background(), requestdeletion.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, IdempotencyKey: key,
	})
	if err != nil || !r1.Created || r1.Request.State != accountdeletion.StateScheduled {
		t.Fatalf("r1=%+v err=%v", r1, err)
	}
	if len(dels.outbox) != 1 {
		t.Fatalf("outbox=%d", len(dels.outbox))
	}
	p, _ := repo.FindByID(context.Background(), alice.ID)
	if p.Status != userprofile.UserStatusDeletionPending {
		t.Fatalf("status=%s", p.Status)
	}

	r2, err := h.Handle(context.Background(), requestdeletion.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, IdempotencyKey: key,
	})
	if err != nil || r2.Created || r2.Request.ID != r1.Request.ID {
		t.Fatalf("replay=%+v err=%v", r2, err)
	}
	if len(dels.outbox) != 1 {
		t.Fatal("replay must not duplicate outbox")
	}

	_, err = h.Handle(context.Background(), requestdeletion.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, IdempotencyKey: uuid.Must(uuid.NewV7()),
	})
	if !errors.Is(err, requestdeletion.ErrConflict) {
		t.Fatalf("conflict err=%v", err)
	}
}

func TestRequestDeletion_HTTP(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	dels := newMemDeletions()
	dels.profiles = repo
	mux := onboardingMuxFull(repo, &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}}, newMemPrefs(), newMemBlocks(), newMemSessions(), dels)

	req := httptest.NewRequest(http.MethodPost, "/me/deletion-requests", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer test")
	req.Header.Set("Idempotency-Key", uuid.Must(uuid.NewV7()).String())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["state"] != "SCHEDULED" {
		t.Fatalf("body=%v", body)
	}
	raw := rec.Body.String()
	if strings.Contains(strings.ToLower(raw), "permanently deleted") {
		t.Fatal("misleading deletion message")
	}
}

// No open request is a normal state: GET answers 200 null (not 404), then the
// request once one exists.
func TestGetDeletion_HTTP_NoneIsNull(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	dels := newMemDeletions()
	dels.profiles = repo
	mux := onboardingMuxFull(repo, &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}}, newMemPrefs(), newMemBlocks(), newMemSessions(), dels)

	get := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/me/deletion-request", nil)
		req.Header.Set("Authorization", "Bearer test")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	if rec := get(); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "null" {
		t.Fatalf("none: status=%d body=%s", rec.Code, rec.Body.String())
	}
	req := httptest.NewRequest(http.MethodPost, "/me/deletion-requests", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer test")
	req.Header.Set("Idempotency-Key", uuid.Must(uuid.NewV7()).String())
	mux.ServeHTTP(httptest.NewRecorder(), req)
	if rec := get(); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SCHEDULED") {
		t.Fatalf("open: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestResolveBatch_OrderDedupeMissing(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	a := putProfile(repo, "sub-a", "aaa")
	b := putProfile(repo, "sub-b", "bbb")
	missing := uuid.Must(uuid.NewV7())
	h := &resolvebatch.Handler{Profiles: repo}
	items, err := h.Handle(context.Background(), []uuid.UUID{b.ID, a.ID, b.ID, missing})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 {
		t.Fatalf("len=%d", len(items))
	}
	if items[0].ID != b.ID || !items[0].Found || items[1].ID != a.ID || items[3].Found {
		t.Fatalf("items=%+v", items)
	}
	_, err = h.Handle(context.Background(), nil)
	if !errors.Is(err, resolvebatch.ErrInvalidInput) {
		t.Fatalf("empty=%v", err)
	}
	tooBig := make([]uuid.UUID, 101)
	for i := range tooBig {
		tooBig[i] = uuid.Must(uuid.NewV7())
	}
	_, err = h.Handle(context.Background(), tooBig)
	if !errors.Is(err, resolvebatch.ErrInvalidInput) {
		t.Fatalf("oversized=%v", err)
	}
}

func TestGetUserStatus_AndInternalHTTP(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	alice.Status = userprofile.UserStatusSuspended
	alice.StatusReason = strPtr("secret-moderation")
	_ = repo.Update(context.Background(), alice)

	h := &getuserstatus.Handler{Profiles: repo}
	st, err := h.Handle(context.Background(), alice.ID)
	if err != nil || st.Status != string(userprofile.UserStatusSuspended) {
		t.Fatalf("st=%+v err=%v", st, err)
	}

	mux := onboardingMuxFull(repo, &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}}, newMemPrefs(), newMemBlocks(), newMemSessions(), newMemDeletions())

	req := httptest.NewRequest(http.MethodGet, "/internal/users/"+alice.ID.String()+"/status", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/internal/users/"+alice.ID.String()+"/status", nil)
	req.Header.Set("X-Glitch-Internal-Key", "test-internal-key")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-moderation") || strings.Contains(rec.Body.String(), "status_reason") {
		t.Fatalf("leaked reason: %s", rec.Body.String())
	}

	body := `{"user_ids":["` + alice.ID.String() + `"]}`
	req = httptest.NewRequest(http.MethodPost, "/internal/users/resolve-batch", strings.NewReader(body))
	req.Header.Set("X-Glitch-Internal-Key", "test-internal-key")
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("batch=%d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/internal/users/by-oidc?issuer="+url.QueryEscape(alice.OIDCIssuer)+"&subject="+url.QueryEscape(alice.OIDCSubject), nil)
	req.Header.Set("X-Glitch-Internal-Key", "test-internal-key")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("by-oidc=%d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), alice.ID.String()) || !strings.Contains(rec.Body.String(), `"status":"SUSPENDED"`) {
		t.Fatalf("by-oidc body=%s", rec.Body.String())
	}
}

func strPtr(s string) *string { return &s }
