package glints

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
)

// Collection kinds, visibilities and roles (design §3.3).
const (
	KindCollab = "COLLAB"
	KindTrail  = "TRAIL"

	RoleOwner       = "OWNER"
	RoleContributor = "CONTRIBUTOR"
	RoleInvited     = "INVITED"

	itemPending  = "PENDING"
	itemApproved = "APPROVED"
)

// CollectionView is a collection as the viewer may see it. Items are only the
// ones the viewer may read; there is no total, so hidden items leak nothing.
type CollectionView struct {
	Collection   ports.Collection
	Role         string
	Items        []ItemView
	Contributors []ports.Contributor
}

// ItemView is one collection item.
type ItemView struct {
	View
	Position  int
	State     string
	AddedBy   uuid.UUID
	Milestone *string
}

func (s *Service) collectionsPort() (ports.Collections, error) {
	if s.Collections == nil {
		return nil, ErrUnavailable
	}
	return s.Collections, nil
}

func collectionErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ports.ErrNotFound) {
		return ErrNotFound
	}
	return fail(err)
}

// roleOf: OWNER, CONTRIBUTOR (ACTIVE), INVITED or "".
func roleOf(c ports.Collection, people []ports.Contributor, me uuid.UUID) string {
	if c.OwnerID == me {
		return RoleOwner
	}
	for _, p := range people {
		if p.UserID == me {
			switch p.State {
			case "ACTIVE":
				return RoleContributor
			case "INVITED":
				return RoleInvited
			}
		}
	}
	return ""
}

// mayView: owner, contributors and invitees always; otherwise not blocked
// and PUBLIC, or FOLLOWERS while following the owner.
func (s *Service) mayView(ctx context.Context, me uuid.UUID, c ports.Collection, role string) (bool, error) {
	if role != "" {
		return true, nil
	}
	blocked, err := s.Users.Blocked(ctx, me, []uuid.UUID{c.OwnerID})
	if err != nil {
		return false, ErrUnavailable
	}
	if blocked[c.OwnerID] {
		return false, nil
	}
	switch c.Visibility {
	case "PUBLIC":
		return true, nil
	case "FOLLOWERS":
		f, err := s.Users.Following(ctx, me, []uuid.UUID{c.OwnerID})
		if err != nil {
			return false, ErrUnavailable
		}
		return f[c.OwnerID], nil
	}
	return false, nil
}

func validVisibility(v string) bool { return v == "PUBLIC" || v == "FOLLOWERS" || v == "ONLY_ME" }

func checkCollectionText(title, description string) error {
	t := strings.TrimSpace(title)
	if t == "" || utf8.RuneCountInString(t) > 120 || utf8.RuneCountInString(description) > 1000 {
		return fmt.Errorf("%w: title 1..120, description up to 1000 characters", ErrInvalid)
	}
	return nil
}

// CreateCollectionInput creates a Collab or a Trail.
type CreateCollectionInput struct {
	Principal
	Kind, Title, Description, Visibility string
}

// CreateCollection stores an ACTIVE collection owned by the caller.
func (s *Service) CreateCollection(ctx context.Context, in CreateCollectionInput) (CollectionView, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return CollectionView{}, err
	}
	cs, err := s.collectionsPort()
	if err != nil {
		return CollectionView{}, err
	}
	if in.Kind != KindCollab && in.Kind != KindTrail {
		return CollectionView{}, fmt.Errorf("%w: kind", ErrInvalid)
	}
	if in.Visibility == "" {
		in.Visibility = "PUBLIC"
	}
	if !validVisibility(in.Visibility) {
		return CollectionView{}, fmt.Errorf("%w: visibility", ErrInvalid)
	}
	if err := checkCollectionText(in.Title, in.Description); err != nil {
		return CollectionView{}, err
	}
	now := s.now()
	c := ports.Collection{ID: uuid.Must(uuid.NewV7()), OwnerID: me, Kind: in.Kind, Title: strings.TrimSpace(in.Title),
		Description: in.Description, Visibility: in.Visibility, State: "ACTIVE", CreatedAt: now, UpdatedAt: now, Version: 1}
	if err := cs.CreateCollection(ctx, c); err != nil {
		return CollectionView{}, fail(err)
	}
	return CollectionView{Collection: c, Role: RoleOwner, Items: []ItemView{}, Contributors: []ports.Contributor{}}, nil
}

// GetCollection returns the collection with the items the viewer may read
// (404 when the viewer may not see the collection at all).
func (s *Service) GetCollection(ctx context.Context, p Principal, id uuid.UUID) (CollectionView, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return CollectionView{}, err
	}
	cs, err := s.collectionsPort()
	if err != nil {
		return CollectionView{}, err
	}
	c, err := cs.GetCollection(ctx, id)
	if err != nil {
		return CollectionView{}, collectionErr(err)
	}
	people, err := cs.Contributors(ctx, id)
	if err != nil {
		return CollectionView{}, fail(err)
	}
	role := roleOf(c, people, me)
	ok, err := s.mayView(ctx, me, c, role)
	if err != nil {
		return CollectionView{}, err
	}
	if !ok {
		return CollectionView{}, ErrNotFound
	}
	items, err := cs.Items(ctx, id)
	if err != nil {
		return CollectionView{}, fail(err)
	}
	ids := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		// Pending submissions: only the owner and the submitter see them.
		if it.State == itemApproved || role == RoleOwner || it.AddedBy == me {
			ids = append(ids, it.GlintID)
		}
	}
	gs, err := s.load(ctx, me, ids)
	if err != nil {
		return CollectionView{}, err
	}
	gs = s.dropHidden(ctx, me, gs)
	vs, err := s.views(ctx, me, gs)
	if err != nil {
		return CollectionView{}, err
	}
	byID := make(map[uuid.UUID]View, len(vs))
	for _, v := range vs {
		byID[v.Glint.ID] = v
	}
	out := CollectionView{Collection: c, Role: role, Items: []ItemView{}, Contributors: []ports.Contributor{}}
	for _, it := range items {
		if v, ok := byID[it.GlintID]; ok {
			out.Items = append(out.Items, ItemView{View: v, Position: it.Position, State: it.State, AddedBy: it.AddedBy, Milestone: it.Milestone})
		}
	}
	for _, pp := range people {
		// Outsiders see who contributes, not who was invited or left.
		if pp.State == "ACTIVE" || role == RoleOwner {
			out.Contributors = append(out.Contributors, pp)
		}
	}
	return out, nil
}

// ListCollections lists the owner's collections the viewer may see (no items).
func (s *Service) ListCollections(ctx context.Context, p Principal, owner uuid.UUID) ([]ports.Collection, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return nil, err
	}
	cs, err := s.collectionsPort()
	if err != nil {
		return nil, err
	}
	all, err := cs.ListCollections(ctx, owner)
	if err != nil {
		return nil, fail(err)
	}
	out := []ports.Collection{}
	for _, c := range all {
		role := ""
		if c.OwnerID == me {
			role = RoleOwner
		} else if c.Visibility == "ONLY_ME" {
			people, err := cs.Contributors(ctx, c.ID)
			if err != nil {
				return nil, fail(err)
			}
			role = roleOf(c, people, me)
		}
		ok, err := s.mayView(ctx, me, c, role)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, c)
		}
	}
	return out, nil
}

// MyCollections: owned, collaborating and invitations of the caller.
func (s *Service) MyCollections(ctx context.Context, p Principal) (owned, joined, invites []ports.Collection, err error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return nil, nil, nil, err
	}
	cs, err := s.collectionsPort()
	if err != nil {
		return nil, nil, nil, err
	}
	if owned, err = cs.ListCollections(ctx, me); err != nil {
		return nil, nil, nil, fail(err)
	}
	if joined, err = cs.Joined(ctx, me, []string{"ACTIVE"}); err != nil {
		return nil, nil, nil, fail(err)
	}
	if invites, err = cs.Joined(ctx, me, []string{"INVITED"}); err != nil {
		return nil, nil, nil, fail(err)
	}
	return owned, joined, invites, nil
}

// owned loads a collection the caller owns (404 for anyone else).
func (s *Service) owned(ctx context.Context, p Principal, id uuid.UUID) (ports.Collections, ports.Collection, uuid.UUID, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return nil, ports.Collection{}, uuid.Nil, err
	}
	cs, err := s.collectionsPort()
	if err != nil {
		return nil, ports.Collection{}, uuid.Nil, err
	}
	c, err := cs.GetCollection(ctx, id)
	if err != nil {
		return nil, ports.Collection{}, uuid.Nil, collectionErr(err)
	}
	if c.OwnerID != me {
		return nil, ports.Collection{}, uuid.Nil, ErrNotFound
	}
	return cs, c, me, nil
}

// PatchCollectionInput edits title, description or visibility.
type PatchCollectionInput struct {
	Principal
	ID                             uuid.UUID
	Version                        int64
	Title, Description, Visibility *string
}

// PatchCollection: owner only, optimistic version.
func (s *Service) PatchCollection(ctx context.Context, in PatchCollectionInput) (ports.Collection, error) {
	cs, c, _, err := s.owned(ctx, in.Principal, in.ID)
	if err != nil {
		return ports.Collection{}, err
	}
	title, desc := c.Title, c.Description
	if in.Title != nil {
		title = *in.Title
	}
	if in.Description != nil {
		desc = *in.Description
	}
	if err := checkCollectionText(title, desc); err != nil {
		return ports.Collection{}, err
	}
	if in.Visibility != nil && !validVisibility(*in.Visibility) {
		return ports.Collection{}, fmt.Errorf("%w: visibility", ErrInvalid)
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		in.Title = &t
	}
	out, err := cs.PatchCollection(ctx, in.ID, in.Version, in.Title, in.Description, in.Visibility, s.now())
	if errors.Is(err, ports.ErrConflict) {
		return out, ErrConflict
	}
	return out, fail(err)
}

// DeleteCollection: owner only. The Glints are untouched.
func (s *Service) DeleteCollection(ctx context.Context, p Principal, id uuid.UUID) error {
	cs, _, _, err := s.owned(ctx, p, id)
	if err != nil {
		return err
	}
	return fail(cs.DeleteCollection(ctx, id, s.now()))
}

// Invite: the owner of a Collab invites someone who has not blocked them.
func (s *Service) Invite(ctx context.Context, p Principal, id, user uuid.UUID) error {
	cs, c, me, err := s.owned(ctx, p, id)
	if err != nil {
		return err
	}
	if c.Kind != KindCollab || user == me || user == uuid.Nil {
		return fmt.Errorf("%w: only a Collab takes contributors", ErrInvalid)
	}
	blocked, err := s.Users.Blocked(ctx, me, []uuid.UUID{user})
	if err != nil {
		return ErrUnavailable
	}
	if blocked[user] {
		return ErrForbidden
	}
	if err := cs.Invite(ctx, id, user, me, s.now()); err != nil {
		if errors.Is(err, ports.ErrLimit) {
			return ErrLimit
		}
		return collectionErr(err)
	}
	return nil
}

// RespondInvite: the invitee accepts (ACTIVE) or declines.
func (s *Service) RespondInvite(ctx context.Context, p Principal, id uuid.UUID, accept bool) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	cs, err := s.collectionsPort()
	if err != nil {
		return err
	}
	if _, err := cs.GetCollection(ctx, id); err != nil {
		return collectionErr(err)
	}
	to := "DECLINED"
	if accept {
		to = "ACTIVE"
	}
	ok, err := cs.SetContributor(ctx, id, me, []string{"INVITED"}, to, s.now())
	if err != nil {
		return fail(err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// Leave: a contributor withdraws; the items they added leave with them.
func (s *Service) Leave(ctx context.Context, p Principal, id uuid.UUID) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	return s.dropContributor(ctx, id, me)
}

// RemoveContributor: the owner removes someone (invitation or contributor).
func (s *Service) RemoveContributor(ctx context.Context, p Principal, id, user uuid.UUID) error {
	if _, _, _, err := s.owned(ctx, p, id); err != nil {
		return err
	}
	return s.dropContributor(ctx, id, user)
}

func (s *Service) dropContributor(ctx context.Context, id, user uuid.UUID) error {
	cs, err := s.collectionsPort()
	if err != nil {
		return err
	}
	ok, err := cs.SetContributor(ctx, id, user, []string{"ACTIVE", "INVITED"}, "LEFT", s.now())
	if err != nil {
		return fail(err)
	}
	if !ok {
		return ErrNotFound
	}
	return fail(cs.RemoveItemsBy(ctx, id, user))
}

// AddItemInput adds one of the caller's own published Glints.
type AddItemInput struct {
	Principal
	ID, GlintID uuid.UUID
	Milestone   *string
}

// AddItem: the owner (Trail or Collab) or an ACTIVE Collab contributor adds
// their own published Glint. The owner's items are approved; a contributor's
// wait for the owner. Each item keeps its own ACL.
func (s *Service) AddItem(ctx context.Context, in AddItemInput) error {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return err
	}
	cs, err := s.collectionsPort()
	if err != nil {
		return err
	}
	c, err := cs.GetCollection(ctx, in.ID)
	if err != nil {
		return collectionErr(err)
	}
	people, err := cs.Contributors(ctx, in.ID)
	if err != nil {
		return fail(err)
	}
	role := roleOf(c, people, me)
	if role != RoleOwner && !(role == RoleContributor && c.Kind == KindCollab) {
		if ok, _ := s.mayView(ctx, me, c, role); ok {
			return ErrForbidden
		}
		return ErrNotFound
	}
	g, err := s.Store.GetGlint(ctx, in.GlintID)
	if err != nil || g.AuthorID != me {
		return ErrNotFound
	}
	if g.State != glint.StatePublished {
		return fmt.Errorf("%w: only published Glints", ErrInvalid)
	}
	if in.Milestone != nil && (c.Kind != KindTrail || utf8.RuneCountInString(*in.Milestone) > 80) {
		return fmt.Errorf("%w: milestones belong to Trails (up to 80 characters)", ErrInvalid)
	}
	state := itemPending
	if role == RoleOwner {
		state = itemApproved
	}
	err = cs.AddItem(ctx, in.ID, ports.CollectionItem{GlintID: g.ID, State: state, AddedBy: me, Milestone: in.Milestone}, s.now())
	switch {
	case errors.Is(err, ports.ErrLimit):
		return ErrLimit
	case errors.Is(err, ports.ErrConflict):
		return ErrConflict
	}
	return collectionErr(err)
}

// PatchItemInput: owner approves, reorders or sets a Trail milestone.
type PatchItemInput struct {
	Principal
	ID, GlintID    uuid.UUID
	Approve        bool
	Milestone      *string
	ClearMilestone bool
	Position       *int
}

// PatchItem: owner only.
func (s *Service) PatchItem(ctx context.Context, in PatchItemInput) error {
	cs, c, _, err := s.owned(ctx, in.Principal, in.ID)
	if err != nil {
		return err
	}
	if in.Milestone != nil && (c.Kind != KindTrail || utf8.RuneCountInString(*in.Milestone) > 80) {
		return fmt.Errorf("%w: milestones belong to Trails (up to 80 characters)", ErrInvalid)
	}
	if in.Position != nil && (*in.Position < 0 || *in.Position > 10*ports.MaxCollectionItems) {
		return fmt.Errorf("%w: position", ErrInvalid)
	}
	var state *string
	if in.Approve {
		a := itemApproved
		state = &a
	}
	return collectionErr(cs.UpdateItem(ctx, in.ID, in.GlintID, state, in.Milestone, in.ClearMilestone, in.Position, s.now()))
}

// RemoveItem: the owner, or whoever added the item.
func (s *Service) RemoveItem(ctx context.Context, p Principal, id, glintID uuid.UUID) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	cs, err := s.collectionsPort()
	if err != nil {
		return err
	}
	c, err := cs.GetCollection(ctx, id)
	if err != nil {
		return collectionErr(err)
	}
	if c.OwnerID != me {
		items, err := cs.Items(ctx, id)
		if err != nil {
			return fail(err)
		}
		mine := false
		for _, it := range items {
			if it.GlintID == glintID && it.AddedBy == me {
				mine = true
			}
		}
		if !mine {
			return ErrNotFound
		}
	}
	return collectionErr(cs.RemoveItem(ctx, id, glintID))
}
