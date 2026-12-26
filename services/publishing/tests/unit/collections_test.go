package unit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	app "github.com/devcldkai229/glitch/services/publishing/internal/application/glints"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
)

// memCollections is an in-memory ports.Collections.
type memCollections struct {
	cols   map[uuid.UUID]ports.Collection
	people map[uuid.UUID][]ports.Contributor
	items  map[uuid.UUID][]ports.CollectionItem
}

func newMemCollections() *memCollections {
	return &memCollections{cols: map[uuid.UUID]ports.Collection{}, people: map[uuid.UUID][]ports.Contributor{},
		items: map[uuid.UUID][]ports.CollectionItem{}}
}
func (m *memCollections) CreateCollection(_ context.Context, c ports.Collection) error {
	m.cols[c.ID] = c
	return nil
}
func (m *memCollections) GetCollection(_ context.Context, id uuid.UUID) (ports.Collection, error) {
	c, ok := m.cols[id]
	if !ok || c.State != "ACTIVE" {
		return c, ports.ErrNotFound
	}
	return c, nil
}
func (m *memCollections) ListCollections(_ context.Context, owner uuid.UUID) ([]ports.Collection, error) {
	var out []ports.Collection
	for _, c := range m.cols {
		if c.OwnerID == owner && c.State == "ACTIVE" {
			out = append(out, c)
		}
	}
	return out, nil
}
func (m *memCollections) Joined(context.Context, uuid.UUID, []string) ([]ports.Collection, error) {
	return nil, nil
}
func (m *memCollections) PatchCollection(context.Context, uuid.UUID, int64, *string, *string, *string, time.Time) (ports.Collection, error) {
	return ports.Collection{}, nil
}
func (m *memCollections) DeleteCollection(_ context.Context, id uuid.UUID, _ time.Time) error {
	c := m.cols[id]
	c.State = "DELETED"
	m.cols[id] = c
	return nil
}
func (m *memCollections) Contributors(_ context.Context, id uuid.UUID) ([]ports.Contributor, error) {
	return m.people[id], nil
}
func (m *memCollections) Invite(_ context.Context, id, user, by uuid.UUID, _ time.Time) error {
	m.people[id] = append(m.people[id], ports.Contributor{UserID: user, State: "INVITED", InvitedBy: by})
	return nil
}
func (m *memCollections) SetContributor(_ context.Context, id, user uuid.UUID, from []string, to string, _ time.Time) (bool, error) {
	for i, p := range m.people[id] {
		for _, f := range from {
			if p.UserID == user && p.State == f {
				m.people[id][i].State = to
				return true, nil
			}
		}
	}
	return false, nil
}
func (m *memCollections) Items(_ context.Context, id uuid.UUID) ([]ports.CollectionItem, error) {
	return m.items[id], nil
}
func (m *memCollections) AddItem(_ context.Context, id uuid.UUID, it ports.CollectionItem, _ time.Time) error {
	for _, x := range m.items[id] {
		if x.GlintID == it.GlintID {
			return ports.ErrConflict
		}
	}
	it.Position = len(m.items[id])
	m.items[id] = append(m.items[id], it)
	return nil
}
func (m *memCollections) UpdateItem(_ context.Context, id, g uuid.UUID, state, _ *string, _ bool, _ *int, _ time.Time) error {
	for i, x := range m.items[id] {
		if x.GlintID == g {
			if state != nil {
				m.items[id][i].State = *state
			}
			return nil
		}
	}
	return ports.ErrNotFound
}
func (m *memCollections) RemoveItem(_ context.Context, id, g uuid.UUID) error {
	for i, x := range m.items[id] {
		if x.GlintID == g {
			m.items[id] = append(m.items[id][:i], m.items[id][i+1:]...)
			return nil
		}
	}
	return ports.ErrNotFound
}
func (m *memCollections) RemoveItemsBy(_ context.Context, id, user uuid.UUID) error {
	var keep []ports.CollectionItem
	for _, x := range m.items[id] {
		if x.AddedBy != user {
			keep = append(keep, x)
		}
	}
	m.items[id] = keep
	return nil
}

func TestCollections_ACL(t *testing.T) {
	t.Parallel()
	w := newWorld()
	mc := newMemCollections()
	w.svc.Collections = mc
	ctx := context.Background()
	owner, viewer := as("author"), as("viewer")

	collab, err := w.svc.CreateCollection(ctx, app.CreateCollectionInput{Principal: owner, Kind: app.KindCollab, Title: "Robot", Visibility: "ONLY_ME"})
	if err != nil {
		t.Fatal(err)
	}
	id := collab.Collection.ID
	if _, err := w.svc.GetCollection(ctx, viewer, id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("ONLY_ME hidden from outsiders: %v", err)
	}
	if err := w.svc.Invite(ctx, owner, id, w.viewer); err != nil {
		t.Fatal(err)
	}
	if v, err := w.svc.GetCollection(ctx, viewer, id); err != nil || v.Role != app.RoleInvited {
		t.Fatalf("invitee sees the collection: %v", err)
	}
	// Before accepting, the invitee cannot add.
	mine := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)
	g := w.store.glints[mine]
	g.AuthorID = w.viewer
	w.store.glints[mine] = g
	if err := w.svc.AddItem(ctx, app.AddItemInput{Principal: viewer, ID: id, GlintID: mine}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("invitee add: %v", err)
	}
	if err := w.svc.RespondInvite(ctx, viewer, id, true); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.AddItem(ctx, app.AddItemInput{Principal: viewer, ID: id, GlintID: mine}); err != nil {
		t.Fatalf("contributor add own: %v", err)
	}
	// Someone else's Glint cannot be added (not found, never forbidden).
	others := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)
	if err := w.svc.AddItem(ctx, app.AddItemInput{Principal: viewer, ID: id, GlintID: others}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("foreign Glint: %v", err)
	}
	if mc.items[id][0].State != "PENDING" {
		t.Fatal("a contributor's item waits for the owner")
	}
	// Owner sees the pending item; opening it to the public keeps it hidden from outsiders.
	if v, _ := w.svc.GetCollection(ctx, owner, id); len(v.Items) != 1 {
		t.Fatal("owner sees pending items")
	}
	c := mc.cols[id]
	c.Visibility = "PUBLIC"
	mc.cols[id] = c
	w.users.ids["stranger"] = uuid.Must(uuid.NewV7())
	if v, err := w.svc.GetCollection(ctx, as("stranger"), id); err != nil || len(v.Items) != 0 {
		t.Fatalf("pending hidden from others: %v %d", err, len(v.Items))
	}
	if err := w.svc.PatchItem(ctx, app.PatchItemInput{Principal: owner, ID: id, GlintID: mine, Approve: true}); err != nil {
		t.Fatal(err)
	}
	if v, _ := w.svc.GetCollection(ctx, as("stranger"), id); len(v.Items) != 1 {
		t.Fatal("approved item visible to the public")
	}
	// The item keeps its own ACL: narrowing the Glint hides it inside the collection.
	g = w.store.glints[mine]
	g.Audience = glint.AudienceOnlyMe
	w.store.glints[mine] = g
	if v, _ := w.svc.GetCollection(ctx, as("stranger"), id); len(v.Items) != 0 {
		t.Fatal("collection must not widen a Glint's audience")
	}
	// Only the owner patches or deletes; leaving takes the items along.
	if err := w.svc.DeleteCollection(ctx, viewer, id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("contributor delete: %v", err)
	}
	if err := w.svc.Leave(ctx, viewer, id); err != nil || len(mc.items[id]) != 0 {
		t.Fatalf("leave: %v %d", err, len(mc.items[id]))
	}
	// A Trail takes no contributors and only the owner adds.
	trail, _ := w.svc.CreateCollection(ctx, app.CreateCollectionInput{Principal: owner, Kind: app.KindTrail, Title: "Build log"})
	if err := w.svc.Invite(ctx, owner, trail.Collection.ID, w.viewer); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("trail invite: %v", err)
	}
	if _, err := w.svc.CreateCollection(ctx, app.CreateCollectionInput{Principal: owner, Kind: "BOARD", Title: "x"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("kind: %v", err)
	}
	// A block hides even a PUBLIC collection.
	w.users.blocked[pair(w.viewer, w.author)] = true
	if _, err := w.svc.GetCollection(ctx, viewer, trail.Collection.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("blocked viewer: %v", err)
	}
}
