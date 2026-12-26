package unit_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
	"github.com/google/uuid"
)

func TestDMRule(t *testing.T) {
	t.Parallel()
	ok := friendship.DMFacts{SenderActive: true, RecipientActive: true, RecipientAllow: true}
	cases := []struct {
		name string
		edit func(*friendship.DMFacts)
		want friendship.DMReason
	}{
		{"stranger allowed", func(*friendship.DMFacts) {}, friendship.DMAllowed},
		{"recipient blocked sender", func(f *friendship.DMFacts) { f.RecipientBlocks = true }, friendship.DMUnavailable},
		{"block both ways hides who", func(f *friendship.DMFacts) { f.RecipientBlocks, f.SenderBlocks = true, true }, friendship.DMUnavailable},
		{"sender blocked recipient", func(f *friendship.DMFacts) { f.SenderBlocks = true }, friendship.DMBlocking},
		{"friends only, stranger", func(f *friendship.DMFacts) { f.RecipientAllow = false }, friendship.DMClosed},
		{"friends only, friend", func(f *friendship.DMFacts) { f.RecipientAllow, f.Friends = false, true }, friendship.DMAllowed},
		{"inactive sender", func(f *friendship.DMFacts) { f.SenderActive = false }, friendship.DMUnavailable},
		{"inactive recipient", func(f *friendship.DMFacts) { f.RecipientActive = false }, friendship.DMUnavailable},
	}
	for _, c := range cases {
		f := ok
		c.edit(&f)
		if got := friendship.DMRule(f); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestFriendshipPairAndRelation(t *testing.T) {
	t.Parallel()
	a, b := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	low, high := friendship.Pair(b, a)
	if low != a || high != b { // v7 ids sort by time
		t.Fatalf("pair order: %s %s", low, high)
	}
	f := friendship.Friendship{UserLowID: low, UserHighID: high, RequesterUserID: a, Status: friendship.StatusPending}
	if f.RelationFor(a) != friendship.RelationOutgoing || f.RelationFor(b) != friendship.RelationIncoming || f.Other(a) != b {
		t.Fatal("pending relation")
	}
	f.Status = friendship.StatusAccepted
	if f.RelationFor(b) != friendship.RelationFriends {
		t.Fatal("accepted relation")
	}
}

// Friend routes need an access token; the internal DM check needs the internal key.
func TestFriendRoutesRequireAuth(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	mux := onboardingMuxFull(repo, &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}}, newMemPrefs(), newMemBlocks(), newMemSessions(), newMemDeletions())
	other := uuid.Must(uuid.NewV7()).String()
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/me/friends"},
		{http.MethodPost, "/me/friends"},
		{http.MethodGet, "/me/friends/summary"},
		{http.MethodGet, "/me/friends/" + other},
		{http.MethodPost, "/me/friends/" + other + "/accept"},
		{http.MethodDelete, "/me/friends/" + other},
		{http.MethodPost, "/internal/users/dm-eligibility"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, strings.NewReader(`{}`)))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status=%d, want 401", c.method, c.path, rec.Code)
		}
	}
}
