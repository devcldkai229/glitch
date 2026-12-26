package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/listsessions"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/session"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

type memSessions struct {
	mu   sync.Mutex
	rows []session.Audit
	err  error
}

func newMemSessions() *memSessions {
	return &memSessions{}
}

func (m *memSessions) seed(rows ...session.Audit) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, rows...)
}

func (m *memSessions) ListByUser(_ context.Context, userID uuid.UUID, cursor *ports.SessionListCursor, limit int) ([]session.Audit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return nil, m.err
	}
	var all []session.Audit
	for _, a := range m.rows {
		if a.UserID != userID {
			continue
		}
		if cursor != nil {
			if a.StartedAt.After(cursor.StartedAt) {
				continue
			}
			if a.StartedAt.Equal(cursor.StartedAt) && a.ID.String() >= cursor.ID.String() {
				continue
			}
		}
		all = append(all, a)
	}
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			less := all[j].StartedAt.After(all[i].StartedAt) ||
				(all[j].StartedAt.Equal(all[i].StartedAt) && all[j].ID.String() > all[i].ID.String())
			if less {
				all[i], all[j] = all[j], all[i]
			}
		}
	}
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

func hash32(b byte) []byte {
	out := make([]byte, 32)
	for i := range out {
		out[i] = b
	}
	return out
}

func TestListSessions_Empty(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	h := &listsessions.Handler{Profiles: repo, Sessions: newMemSessions()}
	out, err := h.Handle(context.Background(), listsessions.Input{
		Issuer: "https://auth.glitch.test", Subject: "sub-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 0 || out.NextCursor != "" {
		t.Fatalf("expected empty got %+v", out)
	}
}

func TestListSessions_MultiplePaginationIsolationRevoked(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	bob := putProfile(repo, "sub-bob", "bob")
	sessions := newMemSessions()

	base := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	label := "Chrome on Windows"
	reason := "logout"
	revokedAt := base.Add(2 * time.Hour)
	id1 := uuid.Must(uuid.NewV7())
	id2 := uuid.Must(uuid.NewV7())
	id3 := uuid.Must(uuid.NewV7())
	// Same started_at for id2/id3 to exercise id tie-break.
	sessions.seed(
		session.Audit{
			ID: id1, UserID: alice.ID, SessionHash: hash32(1), DeviceLabel: &label,
			StartedAt: base.Add(3 * time.Hour), CreatedAt: base, UpdatedAt: base, Version: 1,
		},
		session.Audit{
			ID: id3, UserID: alice.ID, SessionHash: hash32(3),
			StartedAt: base, CreatedAt: base, UpdatedAt: base, Version: 1,
		},
		session.Audit{
			ID: id2, UserID: alice.ID, SessionHash: hash32(2),
			StartedAt: base, RevokedAt: &revokedAt, RevocationReason: &reason,
			CreatedAt: base, UpdatedAt: revokedAt, Version: 2,
		},
		session.Audit{
			ID: uuid.Must(uuid.NewV7()), UserID: bob.ID, SessionHash: hash32(9),
			StartedAt: base.Add(4 * time.Hour), CreatedAt: base, UpdatedAt: base, Version: 1,
		},
	)

	h := &listsessions.Handler{Profiles: repo, Sessions: sessions}
	page1, err := h.Handle(context.Background(), listsessions.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, Limit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page1.Items) != 2 || page1.NextCursor == "" {
		t.Fatalf("page1=%+v", page1)
	}
	if page1.Items[0].ID != id1 {
		t.Fatalf("expected newest first got %s", page1.Items[0].ID)
	}
	if page1.Items[0].CurrentSession {
		t.Fatal("current_session must be false without trusted session id")
	}
	if page1.Items[0].SessionStatus != listsessions.SessionStatusActive {
		t.Fatalf("status=%s", page1.Items[0].SessionStatus)
	}

	page2, err := h.Handle(context.Background(), listsessions.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, Limit: 2, Cursor: page1.NextCursor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page2.Items) != 1 {
		t.Fatalf("page2=%+v", page2)
	}
	// Remaining row is one of the equal-started_at pair; revoked one has reason.
	seen := map[uuid.UUID]listsessions.Item{page1.Items[1].ID: page1.Items[1], page2.Items[0].ID: page2.Items[0]}
	if _, ok := seen[id2]; !ok {
		t.Fatal("missing revoked session in pages")
	}
	if seen[id2].SessionStatus != listsessions.SessionStatusRevoked {
		t.Fatalf("revoked status=%s", seen[id2].SessionStatus)
	}
	if seen[id2].RevocationReason == nil || *seen[id2].RevocationReason != reason {
		t.Fatalf("reason=%v", seen[id2].RevocationReason)
	}
	for _, it := range append(page1.Items, page2.Items...) {
		if it.ID == bob.ID {
			t.Fatal("bob session leaked")
		}
	}
}

func TestListSessions_StorageErrorNoFabrication(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	sessions := newMemSessions()
	sessions.err = errors.New("db unavailable")
	h := &listsessions.Handler{Profiles: repo, Sessions: sessions}
	_, err := h.Handle(context.Background(), listsessions.Input{
		Issuer: "https://auth.glitch.test", Subject: "sub-1",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListSessions_HTTP(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	sessions := newMemSessions()
	label := "iPhone"
	base := time.Now().UTC().Truncate(time.Second)
	sessions.seed(session.Audit{
		ID: uuid.Must(uuid.NewV7()), UserID: alice.ID, SessionHash: hash32(7),
		DeviceLabel: &label, StartedAt: base, CreatedAt: base, UpdatedAt: base, Version: 1,
	})
	mux := onboardingMuxFull(repo, &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}}, newMemPrefs(), newMemBlocks(), sessions, newMemDeletions())

	req := httptest.NewRequest(http.MethodGet, "/me/sessions", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/me/sessions", nil)
	req.Header.Set("Authorization", "Bearer test")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	if containsFold(raw, "session_hash") || containsFold(raw, "user_agent") || containsFold(raw, "ip_prefix") {
		t.Fatalf("leaked sensitive fields: %s", raw)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	items, _ := body["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items=%v", body["items"])
	}
	item, _ := items[0].(map[string]any)
	if item["current_session"] != false {
		t.Fatalf("current_session=%v", item["current_session"])
	}
	if item["session_status"] != "active" {
		t.Fatalf("status=%v", item["session_status"])
	}
	if _, ok := item["session_hash"]; ok {
		t.Fatal("session_hash in JSON")
	}
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

// Write lifecycle (covered against Postgres in tests/integration/sessions_write_test.go).
func (m *memSessions) RegisterSession(_ context.Context, userID uuid.UUID, hash []byte, _ *uuid.UUID, label *string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.rows {
		if string(a.SessionHash) == string(hash) {
			return nil
		}
	}
	m.rows = append(m.rows, session.Audit{ID: uuid.Must(uuid.NewV7()), UserID: userID, SessionHash: hash, DeviceLabel: label, StartedAt: now})
	return nil
}

func (m *memSessions) TouchSession(_ context.Context, userID uuid.UUID, hash []byte, _ time.Time, _ time.Duration) (bool, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.rows {
		if a.UserID == userID && string(a.SessionHash) == string(hash) {
			return a.RevokedAt != nil, true, nil
		}
	}
	return false, false, nil
}

func (m *memSessions) RevokeSession(_ context.Context, userID, id uuid.UUID, reason string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, a := range m.rows {
		if a.UserID == userID && a.ID == id && a.RevokedAt == nil {
			m.rows[i].RevokedAt, m.rows[i].RevocationReason = &now, &reason
			return true, nil
		}
	}
	return false, nil
}

func (m *memSessions) RevokeSessionByHash(_ context.Context, userID uuid.UUID, hash []byte, reason string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, a := range m.rows {
		if a.UserID == userID && string(a.SessionHash) == string(hash) && a.RevokedAt == nil {
			m.rows[i].RevokedAt, m.rows[i].RevocationReason = &now, &reason
		}
	}
	return nil
}

func (m *memSessions) RevokeOtherSessions(_ context.Context, userID uuid.UUID, keep []byte, _, _ *uuid.UUID, now time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for i, a := range m.rows {
		if a.UserID == userID && a.RevokedAt == nil && string(a.SessionHash) != string(keep) {
			m.rows[i].RevokedAt = &now
			n++
		}
	}
	return n, nil
}

func (m *memSessions) CurrentSessionID(_ context.Context, userID uuid.UUID, hash []byte) (uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.rows {
		if a.UserID == userID && string(a.SessionHash) == string(hash) {
			return a.ID, nil
		}
	}
	return uuid.Nil, nil
}
