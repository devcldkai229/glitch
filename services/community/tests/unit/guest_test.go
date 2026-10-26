package unit_test

import (
	"context"
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func TestGuestCanViewChannel_TruthTable(t *testing.T) {
	t.Parallel()
	base := role.EveryoneDefaultAllow
	empty := role.PermissionSet{}
	viewOnly := role.PermissionSet{}.With(role.BitViewChannel)
	denyView := role.PermissionSet{}.With(role.BitViewChannel)

	cases := []struct {
		name        string
		base        role.PermissionSet
		vis         string
		allow, deny role.PermissionSet
		want        bool
	}{
		{"inherit_everyone", base, "INHERIT", empty, empty, true},
		{"public_everyone", base, "PUBLIC", empty, empty, true},
		{"private_no_override", base, "PRIVATE", empty, empty, false},
		{"private_override_allow", empty, "PRIVATE", viewOnly, empty, true},
		{"deny_wins", base, "INHERIT", empty, denyView, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := role.GuestCanViewChannel(tc.base, tc.vis, tc.allow, tc.deny)
			if got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestPreviewPrivateCommunity404(t *testing.T) {
	t.Parallel()
	viewer := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "v"): {ID: viewer, Status: "ACTIVE"},
	}}
	cid := uuid.Must(uuid.NewV7())
	repo := newMemRepo()
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, Slug: "secret", Name: "Secret", Visibility: "PRIVATE", State: "ACTIVE", PolicyVersion: 1,
	}
	repo.slugToID["secret"] = cid
	repo.previews[cid] = ports.PreviewData{
		Header:   repo.headers[cid],
		Everyone: ports.EveryoneRole{Allow: role.EveryoneDefaultAllow},
	}
	h := &previewcommunity.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), testIssuer, "v", "secret", "")
	if err != apperrors.ErrNotFound {
		t.Fatalf("want NOT_FOUND, got %v", err)
	}
}

func TestPreviewOmitsPrivateChannel(t *testing.T) {
	t.Parallel()
	viewer := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "v"): {ID: viewer, Status: "ACTIVE"},
	}}
	cid := uuid.Must(uuid.NewV7())
	catID := uuid.Must(uuid.NewV7())
	generalID := uuid.Must(uuid.NewV7())
	secretID := uuid.Must(uuid.NewV7())
	repo := newMemRepo()
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, Slug: "pub", Name: "Pub", Visibility: "PUBLIC", State: "ACTIVE", PolicyVersion: 3,
	}
	repo.slugToID["pub"] = cid
	repo.previews[cid] = ports.PreviewData{
		Header:     repo.headers[cid],
		Everyone:   ports.EveryoneRole{Allow: role.EveryoneDefaultAllow},
		Categories: []ports.CategoryRow{{ID: catID, Name: "Chung", Position: 1024}},
		Channels: []ports.ChannelRow{
			{ID: generalID, CategoryID: &catID, Name: "general", Slug: "general", ChannelType: "TEXT", Visibility: "INHERIT", Position: 1024},
			{ID: secretID, CategoryID: &catID, Name: "staff", Slug: "staff", ChannelType: "TEXT", Visibility: "PRIVATE", Position: 2048},
		},
	}
	h := &previewcommunity.Handler{Users: users, Repo: repo}
	out, err := h.Handle(context.Background(), testIssuer, "v", "pub", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Categories) != 1 || len(out.Categories[0].Channels) != 1 {
		t.Fatalf("categories=%+v", out.Categories)
	}
	if out.Categories[0].Channels[0].Slug != "general" {
		t.Fatalf("got %s", out.Categories[0].Channels[0].Slug)
	}
}
