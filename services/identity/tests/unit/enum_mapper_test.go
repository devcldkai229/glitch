package unit_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
)

func TestUserStatusValid(t *testing.T) {
	t.Parallel()
	if !userprofile.UserStatusActive.Valid() {
		t.Fatal("ACTIVE should be valid")
	}
	if userprofile.UserStatus("NOPE").Valid() {
		t.Fatal("NOPE should be invalid")
	}
}

func TestProfileMapperRoundTrip(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC().Truncate(time.Millisecond)
	bio := "hello"
	p := userprofile.Profile{
		ID:                uuid.Must(uuid.NewV7()),
		OIDCIssuer:        "https://cognito-idp.example.com/pool",
		OIDCSubject:       "sub-1",
		Handle:            "Alice",
		HandleNormalized:  "alice",
		DisplayName:       "Alice",
		Bio:               &bio,
		Status:            userprofile.UserStatusActive,
		ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt:         now,
		UpdatedAt:         now,
		Version:           1,
	}
	m := postgres.ProfileToModel(p)
	got := postgres.ProfileFromModel(m)
	if got.ID != p.ID || got.HandleNormalized != p.HandleNormalized || got.Status != p.Status {
		t.Fatalf("round-trip mismatch: %+v vs %+v", got, p)
	}
	if got.Bio == nil || *got.Bio != bio {
		t.Fatalf("bio = %v", got.Bio)
	}
}
