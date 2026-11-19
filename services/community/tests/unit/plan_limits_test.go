package unit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/subscriptionclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
)

func i64(v int64) *int64 { return &v }

// The plan's owned_max wins over the hard cap; the new community gets the
// plan's member limit; Subscription down fails closed.
func TestCreateCommunityPlanLimits(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{identityclient.Key(testIssuer, "sub-1"): {ID: owner, Status: "ACTIVE"}}}
	repo := newMemRepo()
	plans := &subscriptionclient.Memory{Values: map[string]ports.Entitlement{
		"community.owned_max":    {Allowed: true, Limit: i64(5)},
		"community.member_limit": {Allowed: true, Limit: i64(500)},
	}}
	h := &createcommunity.Handler{Users: users, Repo: repo, Plans: plans}
	in := createcommunity.Input{Issuer: testIssuer, Subject: "sub-1", Name: "Club", Slug: "club-one"}

	out, err := h.Handle(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if got := repo.headers[out.ID].MemberLimit; got == nil || *got != 500 {
		t.Fatalf("member limit: %v", got)
	}

	repo.ownedCount[owner] = 5
	in.Slug = "club-two"
	_, err = h.Handle(context.Background(), in)
	var q *apperrors.QuotaError
	if !errors.As(err, &q) || q.Feature != "community.owned_max" || q.Limit != 5 || !errors.Is(err, apperrors.ErrQuotaExceeded) {
		t.Fatalf("FREE limit: %v", err)
	}

	plans.Err = errors.New("down")
	if _, err := h.Handle(context.Background(), in); !errors.Is(err, apperrors.ErrUnavailable) {
		t.Fatalf("Subscription down must fail closed: %v", err)
	}
}

// A plan that does not allow channels refuses; Subscription down fails closed.
func TestCreateChannelPlanLimits(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	plans := &subscriptionclient.Memory{Values: map[string]ports.Entitlement{"community.channel_max": {Allowed: false}}}
	h := &createchannel.Handler{Users: &stubUsers{id: owner}, Repo: repo, Plans: plans}
	in := createchannel.Input{Issuer: testIssuer, Subject: "s", CommunityID: cid, Name: "Ideas", ChannelType: "TEXT"}
	var q *apperrors.QuotaError
	if _, err := h.Handle(context.Background(), in); !errors.As(err, &q) || q.Feature != "community.channel_max" {
		t.Fatalf("disallowed: %v", err)
	}
	plans.Err = errors.New("down")
	if _, err := h.Handle(context.Background(), in); !errors.Is(err, apperrors.ErrUnavailable) {
		t.Fatalf("down: %v", err)
	}
}
