package unit_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/upload"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

type memPlans struct {
	mu        sync.Mutex
	maxMB     *int64
	storageMB int64 // remaining monthly storage
	reserved  map[uuid.UUID]int64
	committed map[uuid.UUID]int64
	released  map[uuid.UUID]bool
	err       error
}

func (m *memPlans) Feature(_ context.Context, _ string, _ uuid.UUID, feature string) (ports.Entitlement, error) {
	if m.err != nil {
		return ports.Entitlement{}, m.err
	}
	if feature == upload.FeatureAttachmentMaxMB {
		return ports.Entitlement{Allowed: true, Limit: m.maxMB}, nil
	}
	return ports.Entitlement{Allowed: true}, nil
}

func (m *memPlans) Reserve(_ context.Context, op uuid.UUID, _ string, _ uuid.UUID, _ string, units int64, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if units > m.storageMB {
		return ports.ErrQuotaExceeded
	}
	m.storageMB -= units
	m.reserved[op] = units
	return nil
}

func (m *memPlans) Commit(_ context.Context, op uuid.UUID, units int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.committed[op] = units
	return nil
}

func (m *memPlans) Release(_ context.Context, op uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.released[op] = true
	m.storageMB += m.reserved[op]
	return nil
}

// #23 enforces the community plan's file size and reserves monthly storage;
// over the storage quota is a QUOTA_EXCEEDED with the feature; Subscription
// down fails closed.
func TestUploadPlanLimits(t *testing.T) {
	t.Parallel()
	alice, channel, community := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{identityclient.Key(testIssuer, "alice"): {ID: alice, Status: "ACTIVE"}}}
	authz := &communityclient.MemoryAuthz{Results: map[string]ports.AuthzResult{
		communityclient.Key(alice, channel): {Allowed: true, CommunityID: community},
	}}
	ten := int64(10)
	plans := &memPlans{maxMB: &ten, storageMB: 15, reserved: map[uuid.UUID]int64{}, committed: map[uuid.UUID]int64{}, released: map[uuid.UUID]bool{}}
	h := &upload.Create{Users: users, Authz: authz, Repo: &memAssetRepo{assets: map[uuid.UUID]*memAsset{}}, Store: newMemStore(),
		Bucket: "b", MaxBytes: 100 << 20, Plans: plans}
	in := upload.CreateInput{Issuer: testIssuer, Subject: "alice", ChannelID: channel, Filename: "a.png", ContentType: "image/png"}

	in.Size = 11 << 20 // over the 10 MB plan limit (env allows 100 MB)
	var q *apperrors.QuotaError
	if _, err := h.Handle(context.Background(), in); !errors.As(err, &q) || q.Feature != upload.FeatureAttachmentMaxMB || q.Limit != 10 {
		t.Fatalf("size limit: %v", err)
	}
	in.Size = 9 << 20
	first, err := h.Handle(context.Background(), in)
	if err != nil || plans.reserved[first.AssetID] != 9 {
		t.Fatalf("reserve: %v %v", plans.reserved, err)
	}
	if _, err := h.Handle(context.Background(), in); !errors.As(err, &q) || q.Feature != upload.FeatureStorageMBMonth {
		t.Fatalf("monthly storage: %v", err)
	}
	plans.err = errors.New("down")
	if _, err := h.Handle(context.Background(), in); !errors.Is(err, apperrors.ErrUnavailable) {
		t.Fatalf("down: %v", err)
	}
}
