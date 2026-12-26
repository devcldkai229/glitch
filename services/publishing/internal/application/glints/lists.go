package glints

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
)

// Surfaces of a placement.
const (
	SurfaceCommunity = "COMMUNITY_FEATURED"
	SurfaceChannel   = "CHANNEL_PINNED"
	SurfaceProfile   = "PROFILE_PINNED"
)

// Page is one list page.
type Page struct {
	Items      []View
	Pinned     []View // first page only: placements of this surface the viewer may see
	NextCursor string
}

type cursorJSON struct {
	At time.Time `json:"t"`
	ID uuid.UUID `json:"i"`
}

// EncodeCursor / DecodeCursor are opaque keyset cursors.
func EncodeCursor(c ports.Cursor) string {
	raw, _ := json.Marshal(cursorJSON{At: c.At, ID: c.ID})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(s string) (*ports.Cursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	var c cursorJSON
	if err != nil || json.Unmarshal(raw, &c) != nil || c.ID == uuid.Nil || c.At.IsZero() {
		return nil, ErrInvalid
	}
	return &ports.Cursor{At: c.At, ID: c.ID}, nil
}

// ListInput is a page request.
type ListInput struct {
	Principal
	Limit  int
	Cursor string
}

func (in ListInput) query() (ports.ListQuery, error) {
	l := in.Limit
	if l == 0 {
		l = glint.DefaultPageLimit
	}
	if l < 1 || l > glint.MaxPageLimit {
		return ports.ListQuery{}, ErrInvalid
	}
	c, err := decodeCursor(in.Cursor)
	if err != nil {
		return ports.ListQuery{}, err
	}
	return ports.ListQuery{Limit: l, Before: c}, nil
}

// page loads ids, filters through the ACL, builds views and the next cursor.
// The cursor is built from the last *stored* row, so rows the viewer cannot
// see never stall paging and the page size never reveals them.
func (s *Service) page(ctx context.Context, me uuid.UUID, ids []uuid.UUID, limit int) (Page, error) {
	if len(ids) == 0 {
		return Page{Items: []View{}}, nil
	}
	stored, err := s.glints(ctx, ids)
	if err != nil {
		return Page{}, fail(err)
	}
	gs, err := s.seen(ctx, me, ids, stored)
	if err != nil {
		return Page{}, err
	}
	gs = s.dropHidden(ctx, me, gs)
	vs, err := s.views(ctx, me, gs)
	if err != nil {
		return Page{}, err
	}
	p := Page{Items: vs}
	if n := len(stored); len(ids) == limit && n > 0 && stored[n-1].ID == ids[len(ids)-1] {
		last := stored[n-1] // stored keeps the order of ids
		at := last.CreatedAt
		if last.PublishedAt != nil {
			at = *last.PublishedAt
		}
		p.NextCursor = EncodeCursor(ports.Cursor{At: at, ID: last.ID})
	}
	return p, nil
}

// dropHidden removes Glints and authors the viewer chose "Not interested" on.
func (s *Service) dropHidden(ctx context.Context, me uuid.UUID, gs []glint.Glint) []glint.Glint {
	if len(gs) == 0 {
		return gs
	}
	hg, ha, err := s.Store.Hidden(ctx, me)
	if err != nil || (len(hg) == 0 && len(ha) == 0) {
		return gs
	}
	out := gs[:0]
	for _, g := range gs {
		if !hg[g.ID] && !ha[g.AuthorID] {
			out = append(out, g)
		}
	}
	return out
}

func (s *Service) pinned(ctx context.Context, me uuid.UUID, surface string, id uuid.UUID) ([]View, error) {
	ps, err := s.Store.Placements(ctx, surface, id)
	if err != nil || len(ps) == 0 {
		return []View{}, fail(err)
	}
	ids := make([]uuid.UUID, len(ps))
	byGlint := map[uuid.UUID]ports.Placement{}
	for i, p := range ps {
		ids[i] = p.GlintID
		byGlint[p.GlintID] = p
	}
	// Same ACL as any read: a pin never widens who sees the source.
	gs, err := s.load(ctx, me, ids)
	if err != nil {
		return nil, err
	}
	vs, err := s.views(ctx, me, gs)
	if err != nil {
		return nil, err
	}
	for i := range vs {
		p := byGlint[vs[i].Glint.ID]
		vs[i].Placement = &p
	}
	return vs, nil
}

// ListUser is a profile's PERSONAL Glints for this viewer.
func (s *Service) ListUser(ctx context.Context, in ListInput, author uuid.UUID) (Page, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	audiences := []string{glint.AudiencePublic}
	if me == author {
		audiences = []string{glint.AudiencePublic, glint.AudienceFollowers, glint.AudienceFriends, glint.AudienceOnlyMe}
	} else {
		blocked, err := s.Users.Blocked(ctx, me, []uuid.UUID{author})
		if err != nil {
			return Page{}, ErrUnavailable
		}
		if blocked[author] {
			return Page{Items: []View{}, Pinned: []View{}}, nil
		}
		f, err := s.Users.Following(ctx, me, []uuid.UUID{author})
		if err != nil {
			return Page{}, ErrUnavailable
		}
		if f[author] {
			audiences = append(audiences, glint.AudienceFollowers)
		}
		fr, err := s.Users.Friends(ctx, me, author)
		if err != nil {
			return Page{}, ErrUnavailable
		}
		if fr {
			audiences = append(audiences, glint.AudienceFriends)
		}
	}
	ids, err := s.Store.ListPersonal(ctx, author, audiences, q)
	if err != nil {
		return Page{}, fail(err)
	}
	p, err := s.page(ctx, me, ids, q.Limit)
	if err != nil {
		return Page{}, err
	}
	if q.Before == nil {
		if p.Pinned, err = s.pinned(ctx, me, SurfaceProfile, author); err != nil {
			return Page{}, err
		}
	}
	return p, nil
}

// ListCommunity is the community News tab: COMMUNITY Glints plus the
// featured Glints (any origin inside the community) the viewer may see.
func (s *Service) ListCommunity(ctx context.Context, in ListInput, community uuid.UUID) (Page, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	member, err := s.Communities.Community(ctx, me, community, nil)
	if err != nil {
		return Page{}, ErrUnavailable
	}
	audiences := []string{glint.AudienceMembers, glint.AudiencePublic}
	if !member {
		pub, err := s.Communities.Public(ctx, []uuid.UUID{community})
		if err != nil {
			return Page{}, ErrUnavailable
		}
		if !pub[community] {
			return Page{}, ErrNotFound
		}
		audiences = []string{glint.AudiencePublic}
	}
	ids, err := s.Store.ListCommunity(ctx, community, audiences, q)
	if err != nil {
		return Page{}, fail(err)
	}
	p, err := s.page(ctx, me, ids, q.Limit)
	if err != nil {
		return Page{}, err
	}
	if q.Before == nil {
		if p.Pinned, err = s.pinned(ctx, me, SurfaceCommunity, community); err != nil {
			return Page{}, err
		}
	}
	return p, nil
}

// ListChannel is a channel's Glints tab.
func (s *Service) ListChannel(ctx context.Context, in ListInput, channel uuid.UUID) (Page, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	got, err := s.Communities.Channels(ctx, me, []uuid.UUID{channel}, []string{needRead, needHistory})
	if err != nil {
		return Page{}, ErrUnavailable
	}
	if !got[channel].Allowed {
		return Page{}, ErrNotFound
	}
	ids, err := s.Store.ListChannels(ctx, []uuid.UUID{channel}, q)
	if err != nil {
		return Page{}, fail(err)
	}
	p, err := s.page(ctx, me, ids, q.Limit)
	if err != nil {
		return Page{}, err
	}
	if q.Before == nil {
		if p.Pinned, err = s.pinned(ctx, me, SurfaceChannel, channel); err != nil {
			return Page{}, err
		}
	}
	return p, nil
}

// ListCategory merges the Glints of the channels in a category the viewer
// can read now (Community decides which; the category is not an origin).
func (s *Service) ListCategory(ctx context.Context, in ListInput, community, category uuid.UUID) (Page, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	chans, err := s.Communities.Readable(ctx, me, community, &category)
	if err != nil {
		return Page{}, ErrUnavailable
	}
	if len(chans) == 0 {
		return Page{Items: []View{}, Pinned: []View{}}, nil
	}
	ids, err := s.Store.ListChannels(ctx, chans, q)
	if err != nil {
		return Page{}, fail(err)
	}
	return s.page(ctx, me, ids, q.Limit)
}

func flowKey(q ports.ListQuery) string {
	if q.Before == nil {
		return fmt.Sprint(q.Limit)
	}
	return fmt.Sprintf("%d|%d|%s", q.Limit, q.Before.At.UnixNano(), q.Before.ID)
}

// Flow is the Glint Flow (M2: discoverable PUBLIC Glints, newest first;
// ranking arrives with Discovery in M3). Pages the viewer cannot see are
// refilled at most three times so the loop is bounded.
func (s *Service) Flow(ctx context.Context, in ListInput) (Page, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	var all []View
	var next string
	for round := 0; round < 3; round++ {
		ids, err := s.pages.Do(ctx, flowKey(q), func(ctx context.Context) ([]uuid.UUID, error) { return s.Store.ListDiscoverable(ctx, q) })
		if err != nil {
			return Page{}, fail(err)
		}
		p, err := s.page(ctx, me, ids, q.Limit)
		if err != nil {
			return Page{}, err
		}
		all = append(all, p.Items...)
		next = p.NextCursor
		if len(all) >= q.Limit/2 || next == "" {
			break
		}
		if q.Before, err = decodeCursor(next); err != nil {
			return Page{}, err
		}
	}
	return Page{Items: all, Pinned: []View{}, NextCursor: next}, nil
}

// Relays lists the published answers to a Glint the viewer may see. The
// parent itself must be visible (404 otherwise), so a private Glint's relay
// thread never reveals that it exists.
func (s *Service) Relays(ctx context.Context, in ListInput, parent uuid.UUID) (Page, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	if _, err := s.one(ctx, me, parent); err != nil {
		return Page{}, err
	}
	ids, err := s.Store.ListRelays(ctx, parent, q)
	if err != nil {
		return Page{}, fail(err)
	}
	p, err := s.page(ctx, me, ids, q.Limit)
	p.Pinned = []View{}
	return p, err
}

// Following is the Flow of people the viewer follows: their PERSONAL Glints,
// newest first, each re-checked (FOLLOWERS audience works, blocks win).
// Bounded refill like Flow.
func (s *Service) Following(ctx context.Context, in ListInput) (Page, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	authors, err := s.Users.FollowingIDs(ctx, me)
	if err != nil {
		return Page{}, ErrUnavailable
	}
	if len(authors) == 0 {
		return Page{Items: []View{}, Pinned: []View{}}, nil
	}
	var all []View
	var next string
	for round := 0; round < 3; round++ {
		ids, err := s.Store.ListByAuthors(ctx, authors, q)
		if err != nil {
			return Page{}, fail(err)
		}
		p, err := s.page(ctx, me, ids, q.Limit)
		if err != nil {
			return Page{}, err
		}
		all = append(all, p.Items...)
		next = p.NextCursor
		if len(all) >= q.Limit/2 || next == "" {
			break
		}
		if q.Before, err = decodeCursor(next); err != nil {
			return Page{}, err
		}
	}
	if all == nil {
		all = []View{}
	}
	return Page{Items: all, Pinned: []View{}, NextCursor: next}, nil
}

// Trending is the ranked Flow: Discovery orders eligible ids, this service
// re-checks each against the viewer (ACL, blocks, hides). One bounded page,
// no cursor. Discovery down or empty → newest-first Flow, so the surface never
// goes blank because the ranker is unavailable.
func (s *Service) Trending(ctx context.Context, in ListInput) (Page, error) {
	if s.Discovery == nil || in.Cursor != "" {
		return s.Flow(ctx, in)
	}
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	ids, err := s.Discovery.TrendingGlints(ctx, min(2*q.Limit, 100))
	if err != nil || len(ids) == 0 {
		return s.Flow(ctx, in)
	}
	gs, err := s.load(ctx, me, ids)
	if err != nil {
		return Page{}, err
	}
	gs = s.dropHidden(ctx, me, gs)
	if len(gs) > q.Limit {
		gs = gs[:q.Limit]
	}
	vs, err := s.views(ctx, me, gs)
	if err != nil {
		return Page{}, err
	}
	return Page{Items: vs, Pinned: []View{}}, nil
}

// Studio lists the caller's own Glints (drafts, processing, published).
func (s *Service) Studio(ctx context.Context, in ListInput, states []string) (Page, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	for _, st := range states {
		switch st {
		case glint.StateDraft, glint.StateProcessing, glint.StateFailedProcessing, glint.StatePublished, glint.StateArchived:
		default:
			return Page{}, ErrInvalid
		}
	}
	ids, err := s.Store.ListAuthorStudio(ctx, me, states, q)
	if err != nil {
		return Page{}, fail(err)
	}
	gs, err := s.Store.GetGlints(ctx, ids)
	if err != nil {
		return Page{}, fail(err)
	}
	vs, err := s.views(ctx, me, gs)
	if err != nil {
		return Page{}, err
	}
	p := Page{Items: vs, Pinned: []View{}}
	if len(gs) == q.Limit {
		last := gs[len(gs)-1]
		p.NextCursor = EncodeCursor(ports.Cursor{At: last.UpdatedAt, ID: last.ID})
	}
	return p, nil
}

// ---------------------------------------------------------------------------
// Interactions

// React sets or clears a reaction on a visible Glint; returns the new total.
func (s *Service) React(ctx context.Context, p Principal, id uuid.UUID, key string, on bool) (int64, error) {
	if !glint.ValidReaction(key) {
		return 0, ErrInvalid
	}
	me, err := s.actor(ctx, p)
	if err != nil {
		return 0, err
	}
	g, err := s.one(ctx, me, id)
	if err != nil {
		return 0, err
	}
	if g.State != glint.StatePublished {
		return 0, ErrInvalid
	}
	n, err := s.Store.SetReaction(ctx, id, me, key, on)
	return n, fail(err)
}

// Bookmark sets or clears a private bookmark.
func (s *Service) Bookmark(ctx context.Context, p Principal, id uuid.UUID, on bool) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	if on {
		if _, err := s.one(ctx, me, id); err != nil {
			return err
		}
	}
	return fail(s.Store.SetBookmark(ctx, id, me, on))
}

// Bookmarks lists the caller's bookmarks that are still visible.
func (s *Service) Bookmarks(ctx context.Context, in ListInput) (Page, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return Page{}, err
	}
	q, err := in.query()
	if err != nil {
		return Page{}, err
	}
	ids, err := s.Store.ListBookmarks(ctx, me, q)
	if err != nil {
		return Page{}, fail(err)
	}
	gs, err := s.load(ctx, me, ids)
	if err != nil {
		return Page{}, err
	}
	vs, err := s.views(ctx, me, gs)
	if err != nil {
		return Page{}, err
	}
	return Page{Items: vs, Pinned: []View{}}, nil
}

// Vote casts the caller's single vote on a visible poll.
func (s *Service) Vote(ctx context.Context, p Principal, id uuid.UUID, position int) (View, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return View{}, err
	}
	g, err := s.one(ctx, me, id)
	if err != nil {
		return View{}, err
	}
	if g.Format != glint.FormatPoll || g.State != glint.StatePublished || position < 0 || position >= len(g.Poll) {
		return View{}, ErrInvalid
	}
	if err := s.Store.Vote(ctx, id, me, position); err != nil {
		return View{}, fail(err)
	}
	g, err = s.Store.GetGlint(ctx, id)
	if err != nil {
		return View{}, fail(err)
	}
	vs, err := s.views(ctx, me, []glint.Glint{g})
	if err != nil {
		return View{}, err
	}
	return vs[0], nil
}

// Hide records "Not interested" in a Glint or its author.
func (s *Service) Hide(ctx context.Context, p Principal, id uuid.UUID, author bool) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	g, err := s.one(ctx, me, id)
	if err != nil {
		return err
	}
	if author {
		if g.AuthorID == me {
			return ErrInvalid
		}
		return fail(s.Store.Hide(ctx, me, "AUTHOR", g.AuthorID))
	}
	return fail(s.Store.Hide(ctx, me, "GLINT", id))
}

// ---------------------------------------------------------------------------
// Comments

// CommentView is one comment for the viewer.
type CommentView struct {
	glint.Comment
	Mine bool
}

// Comment adds a top-level comment or a reply (depth ≤ 1).
func (s *Service) Comment(ctx context.Context, p Principal, glintID uuid.UUID, parent *uuid.UUID, body string) (CommentView, error) {
	if err := glint.CheckComment(body); err != nil {
		return CommentView{}, ErrInvalid
	}
	me, err := s.actor(ctx, p)
	if err != nil {
		return CommentView{}, err
	}
	g, err := s.one(ctx, me, glintID)
	if err != nil {
		return CommentView{}, err
	}
	if g.State != glint.StatePublished || !g.AllowComments {
		return CommentView{}, ErrForbidden
	}
	c := glint.Comment{ID: uuid.Must(uuid.NewV7()), GlintID: glintID, AuthorID: me, Body: strings.TrimSpace(body), CreatedAt: s.now()}
	if parent != nil {
		pc, err := s.Store.GetComment(ctx, *parent)
		if err != nil || pc.GlintID != glintID || pc.ParentID != nil || pc.State != "VISIBLE" {
			return CommentView{}, ErrInvalid
		}
		c.ParentID = parent
	}
	out, err := s.Store.AddComment(ctx, c)
	if err != nil {
		return CommentView{}, fail(err)
	}
	return CommentView{Comment: out, Mine: true}, nil
}

// CommentPage is one page of comments.
type CommentPage struct {
	Items      []CommentView
	NextCursor string
}

// Comments lists comments of a visible Glint (top level, or replies of
// parent), oldest first; comments by users in a block with the viewer are left out.
func (s *Service) Comments(ctx context.Context, in ListInput, glintID uuid.UUID, parent *uuid.UUID) (CommentPage, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return CommentPage{}, err
	}
	q, err := in.query()
	if err != nil {
		return CommentPage{}, err
	}
	if _, err := s.one(ctx, me, glintID); err != nil {
		return CommentPage{}, err
	}
	cs, err := s.Store.ListComments(ctx, glintID, parent, q)
	if err != nil {
		return CommentPage{}, fail(err)
	}
	authors := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, c := range cs {
		if c.AuthorID != me && !seen[c.AuthorID] {
			seen[c.AuthorID] = true
			authors = append(authors, c.AuthorID)
		}
	}
	blocked := map[uuid.UUID]bool{}
	if len(authors) > 0 {
		if blocked, err = s.Users.Blocked(ctx, me, authors); err != nil {
			return CommentPage{}, ErrUnavailable
		}
	}
	out := CommentPage{Items: []CommentView{}}
	for _, c := range cs {
		if blocked[c.AuthorID] {
			continue
		}
		if c.State != "VISIBLE" {
			c.Body = ""
		}
		out.Items = append(out.Items, CommentView{Comment: c, Mine: c.AuthorID == me})
	}
	if len(cs) == q.Limit {
		last := cs[len(cs)-1]
		out.NextCursor = EncodeCursor(ports.Cursor{At: last.CreatedAt, ID: last.ID})
	}
	return out, nil
}

// DeleteComment: the comment author deletes; the Glint author or a manager removes.
func (s *Service) DeleteComment(ctx context.Context, p Principal, id uuid.UUID) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	c, err := s.Store.GetComment(ctx, id)
	if err != nil {
		return fail(err)
	}
	if c.State != "VISIBLE" {
		return ErrNotFound
	}
	if c.AuthorID == me {
		return fail(s.Store.DeleteComment(ctx, id, "DELETED", s.now()))
	}
	g, err := s.one(ctx, me, c.GlintID)
	if err != nil {
		return err
	}
	ok := g.AuthorID == me
	if !ok {
		if ok, err = s.mayManage(ctx, me, g); err != nil {
			return err
		}
	}
	if !ok {
		return ErrForbidden
	}
	return fail(s.Store.DeleteComment(ctx, id, "REMOVED", s.now()))
}

// ---------------------------------------------------------------------------
// Placements

// Place pins / features a Glint on a surface. COMMUNITY_FEATURED needs
// MANAGE_GLINTS in the community and a source inside it; CHANNEL_PINNED
// needs MANAGE_GLINTS on the channel and a source in it; PROFILE_PINNED is
// the author's own PERSONAL Glint. At most 10 active per surface.
func (s *Service) Place(ctx context.Context, p Principal, surface string, surfaceID, glintID uuid.UUID, rank int) (ports.Placement, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ports.Placement{}, err
	}
	g, err := s.one(ctx, me, glintID)
	if err != nil {
		return ports.Placement{}, err
	}
	if g.State != glint.StatePublished {
		return ports.Placement{}, ErrInvalid
	}
	switch surface {
	case SurfaceCommunity:
		if g.CommunityID == nil || *g.CommunityID != surfaceID {
			return ports.Placement{}, ErrInvalid
		}
		ok, err := s.Communities.Community(ctx, me, surfaceID, []string{needManage})
		if err != nil {
			return ports.Placement{}, ErrUnavailable
		}
		if !ok {
			return ports.Placement{}, ErrForbidden
		}
	case SurfaceChannel:
		if g.ChannelID == nil || *g.ChannelID != surfaceID {
			return ports.Placement{}, ErrInvalid
		}
		got, err := s.Communities.Channels(ctx, me, []uuid.UUID{surfaceID}, []string{needRead, needManage})
		if err != nil {
			return ports.Placement{}, ErrUnavailable
		}
		if !got[surfaceID].Allowed {
			return ports.Placement{}, ErrForbidden
		}
	case SurfaceProfile:
		if g.Origin != glint.OriginPersonal || g.AuthorID != me || surfaceID != me {
			return ports.Placement{}, ErrForbidden
		}
	default:
		return ports.Placement{}, ErrInvalid
	}
	if rank < 0 || rank > 1000 {
		return ports.Placement{}, ErrInvalid
	}
	pl, _, err := s.Store.Place(ctx, ports.Placement{
		ID: uuid.Must(uuid.NewV7()), GlintID: glintID, SurfaceType: surface, SurfaceID: surfaceID, PlacedBy: me, Rank: rank,
	}, s.now())
	return pl, fail(err)
}

// Unplace removes a placement (same permission as Place, without needing to
// see the source: a manager can always clean a surface).
func (s *Service) Unplace(ctx context.Context, p Principal, surface string, surfaceID, glintID uuid.UUID) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	switch surface {
	case SurfaceCommunity:
		ok, err := s.Communities.Community(ctx, me, surfaceID, []string{needManage})
		if err != nil {
			return ErrUnavailable
		}
		if !ok {
			return ErrForbidden
		}
	case SurfaceChannel:
		got, err := s.Communities.Channels(ctx, me, []uuid.UUID{surfaceID}, []string{needRead, needManage})
		if err != nil {
			return ErrUnavailable
		}
		if !got[surfaceID].Allowed {
			return ErrForbidden
		}
	case SurfaceProfile:
		if surfaceID != me {
			return ErrForbidden
		}
	default:
		return ErrInvalid
	}
	return fail(s.Store.Unplace(ctx, surface, surfaceID, glintID, me, s.now()))
}

// ---------------------------------------------------------------------------
// Uploads

// UploadIntent is a presigned PUT for one source file.
type UploadIntent struct {
	AssetID     uuid.UUID
	UploadURL   string
	ContentType string
}

var uploadTypes = map[string]string{
	"image/jpeg": glint.KindImage, "image/png": glint.KindImage, "image/webp": glint.KindImage, "image/gif": glint.KindImage,
	"video/mp4": glint.KindVideo, "video/webm": glint.KindVideo, "video/quicktime": glint.KindVideo,
	"audio/mpeg": glint.KindAudio, "audio/mp4": glint.KindAudio, "audio/ogg": glint.KindAudio, "audio/wav": glint.KindAudio, "audio/webm": glint.KindAudio,
}

// KindOf maps an allowed upload content type to its media kind.
func KindOf(contentType string) (string, bool) {
	k, ok := uploadTypes[contentType]
	return k, ok
}

func maxBytes(kind string) int64 {
	switch kind {
	case glint.KindVideo:
		return glint.MaxVideoBytes
	case glint.KindAudio:
		return glint.MaxAudioBytes
	}
	return glint.MaxImageBytes
}

// StartUpload registers an asset with a server-generated key and returns a
// presigned PUT into the quarantine bucket.
func (s *Service) StartUpload(ctx context.Context, p Principal, contentType string, size int64) (UploadIntent, error) {
	kind, ok := KindOf(contentType)
	if !ok || size <= 0 || size > maxBytes(kind) {
		return UploadIntent{}, ErrInvalid
	}
	if s.Objects == nil {
		return UploadIntent{}, ErrUnavailable
	}
	me, err := s.actor(ctx, p)
	if err != nil {
		return UploadIntent{}, err
	}
	id := uuid.Must(uuid.NewV7())
	key := fmt.Sprintf("glints/quarantine/%s/%s", me, id)
	if err := s.Store.CreateAsset(ctx, ports.Asset{ID: id, OwnerID: me, Kind: kind, State: "PENDING_UPLOAD",
		ContentType: contentType, SizeBytes: size, QuarantineKey: key, Revision: 1}); err != nil {
		return UploadIntent{}, fail(err)
	}
	url, err := s.Objects.PresignUpload(ctx, key, contentType, size)
	if err != nil {
		return UploadIntent{}, ErrUnavailable
	}
	return UploadIntent{AssetID: id, UploadURL: url, ContentType: contentType}, nil
}

// CompleteUpload checks the object landed with the declared size and queues the scan.
func (s *Service) CompleteUpload(ctx context.Context, p Principal, id uuid.UUID) (ports.Asset, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ports.Asset{}, err
	}
	a, err := s.Store.GetAsset(ctx, id)
	if err != nil || a.OwnerID != me {
		return ports.Asset{}, ErrNotFound
	}
	if a.State != "PENDING_UPLOAD" {
		return a, nil
	}
	size, err := s.Objects.HeadUpload(ctx, a.QuarantineKey)
	if err != nil {
		return ports.Asset{}, ErrInvalid
	}
	if size != a.SizeBytes {
		return ports.Asset{}, ErrInvalid
	}
	a, err = s.Store.CompleteUpload(ctx, id, me, size, s.now())
	return a, fail(err)
}

// GetUpload returns an owned asset's processing state.
func (s *Service) GetUpload(ctx context.Context, p Principal, id uuid.UUID) (ports.Asset, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ports.Asset{}, err
	}
	a, err := s.Store.GetAsset(ctx, id)
	if err != nil || a.OwnerID != me {
		return ports.Asset{}, ErrNotFound
	}
	return a, nil
}
