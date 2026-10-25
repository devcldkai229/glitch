package unit_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
)

type memRepo struct {
	mu          sync.Mutex
	byOIDC      map[string]userprofile.Profile
	handles     map[string]struct{}
	failNext    error
	updateCalls int
}

func newMemRepo() *memRepo {
	return &memRepo{
		byOIDC:  make(map[string]userprofile.Profile),
		handles: make(map[string]struct{}),
	}
}

func key(iss, sub string) string { return iss + "\x00" + sub }

func (m *memRepo) FindByOIDC(_ context.Context, issuer, subject string) (userprofile.Profile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.byOIDC[key(issuer, subject)]
	if !ok {
		return userprofile.Profile{}, postgres.ErrNotFound
	}
	return p, nil
}

func (m *memRepo) FindByOIDCProjected(ctx context.Context, issuer, subject string) (userprofile.Profile, error) {
	return m.FindByOIDC(ctx, issuer, subject)
}

func (m *memRepo) FindByID(_ context.Context, id uuid.UUID) (userprofile.Profile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.byOIDC {
		if p.ID == id {
			return p, nil
		}
	}
	return userprofile.Profile{}, postgres.ErrNotFound
}

func (m *memRepo) FindByIDProjected(ctx context.Context, id uuid.UUID) (userprofile.Profile, error) {
	return m.FindByID(ctx, id)
}

func (m *memRepo) FindByIDsProjected(ctx context.Context, ids []uuid.UUID) ([]userprofile.Profile, error) {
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

func (m *memRepo) FindByIDsInternal(ctx context.Context, ids []uuid.UUID) ([]userprofile.Profile, error) {
	return m.FindByIDsProjected(ctx, ids)
}

func (m *memRepo) FindByHandleNormalized(_ context.Context, handleNormalized string) (userprofile.Profile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.byOIDC {
		if p.HandleNormalized == handleNormalized && p.DeletedAt == nil {
			return p, nil
		}
	}
	return userprofile.Profile{}, postgres.ErrNotFound
}

func (m *memRepo) Create(_ context.Context, p userprofile.Profile) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failNext != nil {
		err := m.failNext
		m.failNext = nil
		return err
	}
	m.byOIDC[key(p.OIDCIssuer, p.OIDCSubject)] = p
	m.handles[p.HandleNormalized] = struct{}{}
	return nil
}

func (m *memRepo) Update(_ context.Context, p userprofile.Profile) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updateCalls++
	m.byOIDC[key(p.OIDCIssuer, p.OIDCSubject)] = p
	m.handles[p.HandleNormalized] = struct{}{}
	return nil
}

func (m *memRepo) UpdateIfVersion(_ context.Context, p userprofile.Profile, expected int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.byOIDC[key(p.OIDCIssuer, p.OIDCSubject)]
	if !ok || cur.Version != expected {
		return false, nil
	}
	m.updateCalls++
	m.byOIDC[key(p.OIDCIssuer, p.OIDCSubject)] = p
	m.handles[p.HandleNormalized] = struct{}{}
	return true, nil
}

func (m *memRepo) FindStatusByID(ctx context.Context, id uuid.UUID) (userprofile.Profile, error) {
	return m.FindByID(ctx, id)
}

func (m *memRepo) HandleExists(_ context.Context, handleNormalized string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.handles[handleNormalized]
	return ok, nil
}

func (m *memRepo) HandleExistsExcept(_ context.Context, handleNormalized string, except uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.byOIDC {
		if p.HandleNormalized == handleNormalized && p.ID != except {
			return true, nil
		}
	}
	return false, nil
}

func TestSyncProfile_CreateThenIdempotent(t *testing.T) {
	repo := newMemRepo()
	fixed := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	h := &syncprofile.Handler{Repo: repo, Now: func() time.Time { return fixed }}

	p1, err := h.Handle(context.Background(), syncprofile.Input{
		Issuer:  "https://cognito-idp.ap-southeast-1.amazonaws.com/pool",
		Subject: "sub-abc",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p1.Status != userprofile.UserStatusActive {
		t.Fatalf("status=%s", p1.Status)
	}

	p2, err := h.Handle(context.Background(), syncprofile.Input{
		Issuer:  "https://cognito-idp.ap-southeast-1.amazonaws.com/pool",
		Subject: "sub-abc",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p1.ID != p2.ID {
		t.Fatalf("id changed %s -> %s", p1.ID, p2.ID)
	}
	if p2.Version != p1.Version+1 {
		t.Fatalf("version=%d want %d", p2.Version, p1.Version+1)
	}
}

func TestSyncProfile_SuspendedForbidden(t *testing.T) {
	repo := newMemRepo()
	id := uuid.Must(uuid.NewV7())
	repo.byOIDC[key("iss", "sub")] = userprofile.Profile{
		ID: id, OIDCIssuer: "iss", OIDCSubject: "sub",
		Handle: "u", HandleNormalized: "u", DisplayName: "u",
		Status: userprofile.UserStatusSuspended, Version: 1,
	}
	h := &syncprofile.Handler{Repo: repo}
	_, err := h.Handle(context.Background(), syncprofile.Input{Issuer: "iss", Subject: "sub"})
	if !errors.Is(err, syncprofile.ErrForbidden) {
		t.Fatalf("err=%v", err)
	}
}

func TestGetMe_LazySync(t *testing.T) {
	repo := newMemRepo()
	syncH := &syncprofile.Handler{Repo: repo}
	getMe := &getme.Handler{Repo: repo, Sync: syncH}
	p, err := getMe.Handle(context.Background(), getme.Input{
		Issuer: "https://cognito-idp.ap-southeast-1.amazonaws.com/pool", Subject: "new-user",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.OIDCSubject != "new-user" {
		t.Fatalf("subject=%s", p.OIDCSubject)
	}
}

func TestGetMe_ExistingDoesNotUpdate(t *testing.T) {
	repo := newMemRepo()
	fixed := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	id := uuid.Must(uuid.NewV7())
	repo.byOIDC[key("iss", "sub")] = userprofile.Profile{
		ID: id, OIDCIssuer: "iss", OIDCSubject: "sub",
		Handle: "alice", HandleNormalized: "alice", DisplayName: "Alice",
		Status: userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt: fixed, UpdatedAt: fixed, Version: 3,
	}
	syncH := &syncprofile.Handler{Repo: repo, Now: func() time.Time { return fixed.Add(time.Hour) }}
	getMe := &getme.Handler{Repo: repo, Sync: syncH}

	p, err := getMe.Handle(context.Background(), getme.Input{Issuer: "iss", Subject: "sub"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != 3 {
		t.Fatalf("version=%d want 3 (no last_seen bump)", p.Version)
	}
	if repo.updateCalls != 0 {
		t.Fatalf("Update called %d times; GET /me must be read-only for existing rows", repo.updateCalls)
	}
}

func TestGetMe_SuspendedForbidden(t *testing.T) {
	repo := newMemRepo()
	id := uuid.Must(uuid.NewV7())
	repo.byOIDC[key("iss", "sub")] = userprofile.Profile{
		ID: id, OIDCIssuer: "iss", OIDCSubject: "sub",
		Handle: "u", HandleNormalized: "u", DisplayName: "u",
		Status: userprofile.UserStatusSuspended, Version: 1,
	}
	getMe := &getme.Handler{Repo: repo, Sync: &syncprofile.Handler{Repo: repo}}
	_, err := getMe.Handle(context.Background(), getme.Input{Issuer: "iss", Subject: "sub"})
	if !errors.Is(err, syncprofile.ErrForbidden) {
		t.Fatalf("err=%v", err)
	}
	if repo.updateCalls != 0 {
		t.Fatalf("Update called on forbidden getme")
	}
}
