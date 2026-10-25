package unit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/unblock"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

type memBlocks struct {
	mu     sync.Mutex
	byPair map[string]userprofile.Block
	outbox []struct {
		Type string
		ports.BlockEventPayload
	}
}

func newMemBlocks() *memBlocks {
	return &memBlocks{byPair: map[string]userprofile.Block{}}
}

func blockKey(blocker, blocked uuid.UUID) string {
	return blocker.String() + "|" + blocked.String()
}

func (m *memBlocks) Upsert(_ context.Context, b userprofile.Block, event *ports.BlockEventPayload) (userprofile.Block, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := blockKey(b.BlockerUserID, b.BlockedUserID)
	emit := false
	if cur, ok := m.byPair[k]; ok {
		active := cur.ExpiresAt == nil || cur.ExpiresAt.After(time.Now().UTC())
		if active {
			return cur, nil // idempotent; no outbox
		}
		cur.ReasonCode = b.ReasonCode
		cur.ExpiresAt = nil
		cur.UpdatedAt = b.UpdatedAt
		cur.Version++
		m.byPair[k] = cur
		b = cur
		emit = true
	} else {
		m.byPair[k] = b
		emit = true
	}
	if emit && event != nil {
		m.outbox = append(m.outbox, struct {
			Type string
			ports.BlockEventPayload
		}{Type: "identity.user.blocked", BlockEventPayload: *event})
	}
	return b, nil
}

func (m *memBlocks) ListByBlocker(_ context.Context, blockerID uuid.UUID, cursor *ports.BlockListCursor, limit int) ([]userprofile.Block, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	var all []userprofile.Block
	for _, b := range m.byPair {
		if b.BlockerUserID != blockerID {
			continue
		}
		if b.ExpiresAt != nil && !b.ExpiresAt.After(now) {
			continue
		}
		if cursor != nil {
			if b.CreatedAt.After(cursor.CreatedAt) {
				continue
			}
			if b.CreatedAt.Equal(cursor.CreatedAt) && b.ID.String() >= cursor.ID.String() {
				continue
			}
		}
		all = append(all, b)
	}
	// Sort DESC by created_at, id
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			less := all[j].CreatedAt.After(all[i].CreatedAt) ||
				(all[j].CreatedAt.Equal(all[i].CreatedAt) && all[j].ID.String() > all[i].ID.String())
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

func (m *memBlocks) Delete(_ context.Context, blockerID, blockedID uuid.UUID, event *ports.BlockEventPayload) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := blockKey(blockerID, blockedID)
	if _, ok := m.byPair[k]; !ok {
		return false, nil
	}
	delete(m.byPair, k)
	if event != nil {
		m.outbox = append(m.outbox, struct {
			Type string
			ports.BlockEventPayload
		}{Type: "identity.user.unblocked", BlockEventPayload: *event})
	}
	return true, nil
}

func (m *memBlocks) Exists(_ context.Context, blockerID, blockedID uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.byPair[blockKey(blockerID, blockedID)]
	if !ok {
		return false, nil
	}
	if b.ExpiresAt != nil && !b.ExpiresAt.After(time.Now().UTC()) {
		return false, nil
	}
	return true, nil
}

func TestCreateBlock_SuccessAndIdempotent(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	bob := putProfile(repo, "sub-bob", "bob")
	blocks := newMemBlocks()
	h := &createblock.Handler{Profiles: repo, Blocks: blocks}

	b1, err := h.Handle(context.Background(), createblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if b1.BlockerUserID != alice.ID || b1.BlockedUserID != bob.ID {
		t.Fatalf("block=%+v", b1)
	}
	if b1.ReasonCode == nil || *b1.ReasonCode != userprofile.BlockReasonUserChoice {
		t.Fatalf("reason=%v", b1.ReasonCode)
	}
	if b1.ExpiresAt != nil {
		t.Fatal("expires_at must be nil")
	}

	b2, err := h.Handle(context.Background(), createblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if b2.ID != b1.ID || b2.Version != 1 {
		t.Fatalf("idempotent active block must keep version=1 got id=%s ver=%d", b2.ID, b2.Version)
	}
	if len(blocks.outbox) != 1 {
		t.Fatalf("outbox=%d want 1", len(blocks.outbox))
	}
}

func TestCreateBlock_SelfUnknownExpiredReactivate(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	bob := putProfile(repo, "sub-bob", "bob")
	blocks := newMemBlocks()
	h := &createblock.Handler{Profiles: repo, Blocks: blocks}

	_, err := h.Handle(context.Background(), createblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: alice.ID,
	})
	if err != createblock.ErrInvalidInput {
		t.Fatalf("self: %v", err)
	}

	_, err = h.Handle(context.Background(), createblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: uuid.Must(uuid.NewV7()),
	})
	if err != createblock.ErrNotFound {
		t.Fatalf("unknown: %v", err)
	}

	_, err = h.Handle(context.Background(), createblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID, ExpiresAtSet: true,
	})
	if err != createblock.ErrInvalidInput {
		t.Fatalf("expires: %v", err)
	}

	past := time.Now().UTC().Add(-time.Hour)
	reason := userprofile.BlockReasonUserChoice
	_, _ = blocks.Upsert(context.Background(), userprofile.Block{
		ID: uuid.Must(uuid.NewV7()), BlockerUserID: alice.ID, BlockedUserID: bob.ID,
		ReasonCode: &reason, ExpiresAt: &past, CreatedAt: past, UpdatedAt: past, Version: 1,
	}, nil)
	out, err := h.Handle(context.Background(), createblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.ExpiresAt != nil || out.Version != 2 {
		t.Fatalf("reactivate=%+v", out)
	}
}

func TestUnblock_IdempotentTwice(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	bob := putProfile(repo, "sub-bob", "bob")
	blocks := newMemBlocks()
	createH := &createblock.Handler{Profiles: repo, Blocks: blocks}
	delH := &unblock.Handler{Profiles: repo, Blocks: blocks}

	_, _ = createH.Handle(context.Background(), createblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	})
	if err := delH.Handle(context.Background(), unblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := delH.Handle(context.Background(), unblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	}); err != nil {
		t.Fatal(err)
	}
	ok, _ := blocks.Exists(context.Background(), alice.ID, bob.ID)
	if ok {
		t.Fatal("expected deleted")
	}
	unblocked := 0
	for _, e := range blocks.outbox {
		if e.Type == "identity.user.unblocked" {
			unblocked++
		}
	}
	if unblocked != 1 {
		t.Fatalf("unblocked outbox=%d", unblocked)
	}
}

func TestListBlocks_IsolationAndPagination(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	bob := putProfile(repo, "sub-bob", "bob")
	carol := putProfile(repo, "sub-carol", "carol")
	dave := putProfile(repo, "sub-dave", "dave")
	blocks := newMemBlocks()
	createH := &createblock.Handler{Profiles: repo, Blocks: blocks}
	listH := &listblocks.Handler{Profiles: repo, Blocks: blocks}

	for _, target := range []uuid.UUID{bob.ID, carol.ID, dave.ID} {
		if _, err := createH.Handle(context.Background(), createblock.Input{
			Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: target,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Reverse block must not appear in Alice's list.
	_, _ = createH.Handle(context.Background(), createblock.Input{
		Issuer: bob.OIDCIssuer, Subject: bob.OIDCSubject, BlockedUserID: alice.ID,
	})

	page1, err := listH.Handle(context.Background(), listblocks.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, Limit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page1.Items) != 2 || page1.NextCursor == "" {
		t.Fatalf("page1=%+v", page1)
	}
	page2, err := listH.Handle(context.Background(), listblocks.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, Limit: 2, Cursor: page1.NextCursor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page2.Items) != 1 {
		t.Fatalf("page2=%+v", page2)
	}
	seen := map[uuid.UUID]bool{}
	for _, it := range append(page1.Items, page2.Items...) {
		seen[it.Block.BlockedUserID] = true
		if it.Block.BlockedUserID == bob.ID && it.Handle != "bob" {
			t.Fatalf("hydrate=%+v", it)
		}
	}
	if !seen[bob.ID] || !seen[carol.ID] || !seen[dave.ID] {
		t.Fatalf("seen=%v", seen)
	}
}

func TestBlocks_HTTP(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	bob := putProfile(repo, "sub-bob", "bob")
	blocks := newMemBlocks()
	mux := onboardingMuxFull(repo, &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}}, newMemPrefs(), blocks, newMemSessions(), newMemDeletions())

	body := `{"blocked_user_id":"` + bob.ID.String() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/me/blocks", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer test")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("post status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created["blocked_user_id"] != bob.ID.String() {
		t.Fatalf("created=%v", created)
	}

	req = httptest.NewRequest(http.MethodGet, "/me/blocks", nil)
	req.Header.Set("Authorization", "Bearer test")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodDelete, "/me/blocks/"+bob.ID.String(), nil)
	req.Header.Set("Authorization", "Bearer test")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodDelete, "/me/blocks/"+bob.ID.String(), nil)
	req.Header.Set("Authorization", "Bearer test")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete2 status=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/me/blocks", strings.NewReader(`{"blocked_user_id":"`+alice.ID.String()+`"}`))
	req.Header.Set("Authorization", "Bearer test")
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("self status=%d", rec.Code)
	}
}

func TestCreateBlock_SuspendedTarget(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	alice := putProfile(repo, "sub-1", "alice")
	bob := putProfile(repo, "sub-bob", "bob")
	bob.Status = userprofile.UserStatusSuspended
	_ = repo.Update(context.Background(), bob)
	h := &createblock.Handler{Profiles: repo, Blocks: newMemBlocks()}
	_, err := h.Handle(context.Background(), createblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	})
	if err != createblock.ErrNotFound {
		t.Fatalf("err=%v", err)
	}
}
