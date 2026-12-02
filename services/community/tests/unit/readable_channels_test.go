package unit_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

type fixedDirectory struct {
	dir   ports.CommunityChannels
	found bool
}

func (f fixedDirectory) LoadCommunityChannels(context.Context, uuid.UUID) (ports.CommunityChannels, bool, error) {
	return f.dir, f.found, nil
}

// fixedAuthz returns a prepared batch restricted to the requested channels.
type fixedAuthz struct {
	batch ports.AuthzBatch
	calls int
}

func (f *fixedAuthz) LoadAuthzBatch(_ context.Context, _ uuid.UUID, ids []uuid.UUID) (ports.AuthzBatch, error) {
	f.calls++
	out := ports.AuthzBatch{Channels: map[uuid.UUID]role.ChannelEval{}, Communities: f.batch.Communities, Overrides: f.batch.Overrides}
	for _, id := range ids {
		if ch, ok := f.batch.Channels[id]; ok {
			out.Channels[id] = ch
		}
	}
	return out, nil
}

type readableFixture struct {
	community, public, announce, private uuid.UUID
	everyone                             uuid.UUID
	directory                            fixedDirectory
	authz                                *fixedAuthz
}

func newReadableFixture(memberStatus, communityState string) readableFixture {
	f := readableFixture{
		community: uuid.Must(uuid.NewV7()), public: uuid.Must(uuid.NewV7()),
		announce: uuid.Must(uuid.NewV7()), private: uuid.Must(uuid.NewV7()),
		everyone: uuid.Must(uuid.NewV7()),
	}
	ch := func(id uuid.UUID, vis, state string) role.ChannelEval {
		return role.ChannelEval{ID: id, CommunityID: f.community, Visibility: vis, State: state, ChannelType: "TEXT"}
	}
	f.directory = fixedDirectory{found: true, dir: ports.CommunityChannels{
		CommunityState: communityState,
		AI:             ports.AISettings{Enabled: true, DisabledChannelIDs: []uuid.UUID{f.announce}},
		Channels: []ports.ChannelRef{
			{ID: f.public, State: "ACTIVE"}, {ID: f.announce, State: "ARCHIVED"}, {ID: f.private, State: "ACTIVE"},
		},
	}}
	f.authz = &fixedAuthz{batch: ports.AuthzBatch{
		Channels: map[uuid.UUID]role.ChannelEval{
			f.public:   ch(f.public, "PUBLIC", "ACTIVE"),
			f.announce: ch(f.announce, "PUBLIC", "ARCHIVED"),
			f.private:  ch(f.private, "PRIVATE", "ACTIVE"),
		},
		Communities: map[uuid.UUID]*ports.CommunityAuthz{f.community: {
			MembershipID: uuid.Must(uuid.NewV7()), MemberStatus: memberStatus, OwnerUserID: uuid.Must(uuid.NewV7()),
			CommunityState: communityState, PolicyVersion: 42,
			Roles: []role.EvalRole{{ID: f.everyone, IsDefault: true,
				Allow: role.PermissionSet{}.With(role.BitViewChannel, role.BitReadHistory, role.BitSendMessages)}},
		}},
		// The private channel denies VIEW_CHANNEL to @everyone.
		Overrides: map[uuid.UUID][]role.ChannelOverride{f.private: {{
			PrincipalType: "ROLE", PrincipalID: f.everyone, Deny: role.PermissionSet{}.With(role.BitViewChannel),
		}}},
	}}
	return f
}

func (f readableFixture) handler() *internalauthz.ReadableHandler {
	return &internalauthz.ReadableHandler{Repo: f.authz, Directory: f.directory, Now: func() time.Time { return time.Now() }}
}

func TestReadableChannels_MemberSeesOnlyReadableChannels(t *testing.T) {
	t.Parallel()
	f := newReadableFixture("ACTIVE", "ACTIVE")
	out, err := f.handler().Handle(context.Background(), internalauthz.ReadableInput{UserID: uuid.Must(uuid.NewV7()), CommunityID: f.community})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(out.ChannelIDs, f.private) {
		t.Fatal("private channel without VIEW_CHANNEL must not be readable")
	}
	if !slices.Contains(out.ChannelIDs, f.public) || !slices.Contains(out.ChannelIDs, f.announce) {
		t.Fatalf("public and archived channels stay readable, got %v", out.ChannelIDs)
	}
	if out.PolicyVersion != 42 || !out.AIEnabled || len(out.AIDisabledChannels) != 1 || f.authz.calls != 1 {
		t.Fatalf("unexpected result %+v calls=%d", out, f.authz.calls)
	}
}

func TestReadableChannels_DeniedCases(t *testing.T) {
	t.Parallel()
	cases := map[string]readableFixture{
		"banned":             newReadableFixture("BANNED", "ACTIVE"),
		"left":               newReadableFixture("LEFT", "ACTIVE"),
		"archived_community": newReadableFixture("ACTIVE", "ARCHIVED"),
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, err := f.handler().Handle(context.Background(), internalauthz.ReadableInput{UserID: uuid.Must(uuid.NewV7()), CommunityID: f.community})
			if err != nil {
				t.Fatal(err)
			}
			if len(out.ChannelIDs) != 0 {
				t.Fatalf("expected no channels, got %v", out.ChannelIDs)
			}
		})
	}
	t.Run("non_member", func(t *testing.T) {
		t.Parallel()
		f := newReadableFixture("ACTIVE", "ACTIVE")
		delete(f.authz.batch.Communities, f.community)
		out, err := f.handler().Handle(context.Background(), internalauthz.ReadableInput{UserID: uuid.Must(uuid.NewV7()), CommunityID: f.community})
		if err != nil || len(out.ChannelIDs) != 0 {
			t.Fatalf("non-member must get nothing: %v %v", out.ChannelIDs, err)
		}
	})
	t.Run("unknown_community", func(t *testing.T) {
		t.Parallel()
		f := newReadableFixture("ACTIVE", "ACTIVE")
		f.directory.found = false
		out, err := f.handler().Handle(context.Background(), internalauthz.ReadableInput{UserID: uuid.Must(uuid.NewV7()), CommunityID: f.community})
		if err != nil || len(out.ChannelIDs) != 0 || f.authz.calls != 0 {
			t.Fatalf("unknown community: %v %v calls=%d", out.ChannelIDs, err, f.authz.calls)
		}
	})
	t.Run("invalid_input", func(t *testing.T) {
		t.Parallel()
		f := newReadableFixture("ACTIVE", "ACTIVE")
		_, err := f.handler().Handle(context.Background(), internalauthz.ReadableInput{UserID: uuid.Nil, CommunityID: f.community})
		if !errors.Is(err, apperrors.ErrInvalidInput) {
			t.Fatalf("want invalid input, got %v", err)
		}
		_, err = f.handler().Handle(context.Background(), internalauthz.ReadableInput{UserID: uuid.Must(uuid.NewV7()), CommunityID: f.community, Need: []string{"NOT_A_BIT"}})
		if !errors.Is(err, apperrors.ErrInvalidInput) {
			t.Fatalf("want invalid input for unknown bit, got %v", err)
		}
	})
}

func TestListChannels_UnknownCommunity(t *testing.T) {
	t.Parallel()
	h := &internalauthz.ListChannelsHandler{Directory: fixedDirectory{}}
	if _, err := h.Handle(context.Background(), uuid.Must(uuid.NewV7())); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

// GL-ADR-038: a category filter keeps only readable channels in that category.
func TestReadableChannels_CategoryFilter(t *testing.T) {
	t.Parallel()
	f := newReadableFixture("ACTIVE", "ACTIVE")
	cat, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	f.directory.dir.Channels[0].CategoryID = &cat // public, readable
	f.directory.dir.Channels[1].CategoryID = &other
	f.directory.dir.Channels[2].CategoryID = &cat // private, not readable
	out, err := f.handler().Handle(context.Background(), internalauthz.ReadableInput{UserID: uuid.Must(uuid.NewV7()), CommunityID: f.community, CategoryID: &cat})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.ChannelIDs) != 1 || out.ChannelIDs[0] != f.public {
		t.Fatalf("category filter: got %v, want only the public channel", out.ChannelIDs)
	}
	empty := uuid.Must(uuid.NewV7())
	out, err = f.handler().Handle(context.Background(), internalauthz.ReadableInput{UserID: uuid.Must(uuid.NewV7()), CommunityID: f.community, CategoryID: &empty})
	if err != nil || len(out.ChannelIDs) != 0 {
		t.Fatalf("empty category: %v %v", out.ChannelIDs, err)
	}
}
