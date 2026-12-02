package unit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/identity/internal/application/canceldeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

type fakeOwnership struct {
	owned []ports.OwnedCommunity
	err   error
}

func (f fakeOwnership) OwnedCommunities(context.Context, uuid.UUID) ([]ports.OwnedCommunity, error) {
	return f.owned, f.err
}

// An owner is refused (409 with the list); an unreachable Community fails closed.
func TestRequestDeletion_OwnerGuard(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	bob := putProfile(repo, "sub-own", "bob")
	dels := newMemDeletions()
	dels.profiles = repo
	in := requestdeletion.Input{Issuer: bob.OIDCIssuer, Subject: bob.OIDCSubject, IdempotencyKey: uuid.Must(uuid.NewV7())}

	owned := []ports.OwnedCommunity{{ID: uuid.Must(uuid.NewV7()), Slug: "bobs-place", Name: "Bob's place"}}
	h := &requestdeletion.Handler{Profiles: repo, Deletions: dels, Ownership: fakeOwnership{owned: owned}}
	_, err := h.Handle(context.Background(), in)
	var owns *requestdeletion.OwnsCommunitiesError
	if !errors.As(err, &owns) || len(owns.Communities) != 1 || owns.Communities[0].Slug != "bobs-place" {
		t.Fatalf("owner must be refused with the list, got %v", err)
	}

	h.Ownership = fakeOwnership{err: errors.New("down")}
	if _, err := h.Handle(context.Background(), in); !errors.Is(err, requestdeletion.ErrUnavailable) {
		t.Fatalf("Community down must fail closed, got %v", err)
	}
	if p, _ := repo.FindByID(context.Background(), bob.ID); p.Status != userprofile.UserStatusActive {
		t.Fatal("refused requests must not touch the profile")
	}
}

// A scheduled request can be cancelled once; the account is ACTIVE again.
func TestCancelDeletion(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	carol := putProfile(repo, "sub-cancel", "carol")
	dels := newMemDeletions()
	dels.profiles = repo
	req := &requestdeletion.Handler{Profiles: repo, Deletions: dels, Ownership: fakeOwnership{}}
	if _, err := req.Handle(context.Background(), requestdeletion.Input{
		Issuer: carol.OIDCIssuer, Subject: carol.OIDCSubject, IdempotencyKey: uuid.Must(uuid.NewV7()),
	}); err != nil {
		t.Fatal(err)
	}

	c := &canceldeletion.Handler{Profiles: repo, Deletions: dels}
	in := canceldeletion.Input{Issuer: carol.OIDCIssuer, Subject: carol.OIDCSubject}
	out, err := c.Handle(context.Background(), in)
	if err != nil || out.State != accountdeletion.StateCancelled {
		t.Fatalf("cancel: %+v %v", out, err)
	}
	if p, _ := repo.FindByID(context.Background(), carol.ID); p.Status != userprofile.UserStatusActive {
		t.Fatalf("status after cancel: %s", p.Status)
	}
	if _, err := c.Handle(context.Background(), in); !errors.Is(err, canceldeletion.ErrNotFound) {
		t.Fatalf("second cancel: %v", err)
	}
	if _, err := c.Handle(context.Background(), canceldeletion.Input{}); !errors.Is(err, canceldeletion.ErrInvalidInput) {
		t.Fatalf("missing principal: %v", err)
	}
}

// Processing cannot be cancelled.
func TestCancelDeletion_NotAfterStart(t *testing.T) {
	t.Parallel()
	if accountdeletion.CanTransition(accountdeletion.StateProcessing, accountdeletion.StateCancelled) {
		t.Fatal("processing→cancelled must be refused")
	}
}
