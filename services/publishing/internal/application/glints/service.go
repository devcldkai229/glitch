// Package glints is Publishing's application layer (GL-ADR-038): the
// composer (drafts, uploads, publish), every read surface with the viewer's
// ACL decided here (never by the client), interactions and placements.
//
// Read rule, applied to every Glint that leaves this service:
//   - only PUBLISHED, not removed by moderation, not expired (the author also
//     sees their own drafts);
//   - a block in either direction between viewer and author hides it;
//   - PERSONAL: ONLY_ME author; FOLLOWERS author or an accepted follower;
//     FRIENDS author or a friend; PUBLIC anyone;
//   - COMMUNITY: MEMBERS active members; PUBLIC members or anyone when the
//     community itself is PUBLIC;
//   - CHANNEL: VIEW_CHANNEL + READ_HISTORY on that channel, now.
//
// A placement (pin / feature) never widens that rule. Any authority error
// fails closed (the caller gets ErrUnavailable, never a partial leak).
package glints

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/coalesce"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
)

// Application errors (mapped by the HTTP adapter).
var (
	ErrInvalid     = errors.New("glints: invalid input")
	ErrNotFound    = errors.New("glints: not found")
	ErrForbidden   = errors.New("glints: forbidden")
	ErrConflict    = errors.New("glints: version conflict")
	ErrUnavailable = errors.New("glints: authority unavailable")
	ErrLimit       = errors.New("glints: limit reached")
	ErrNotReady    = errors.New("glints: media not ready")
)

const (
	needRead    = "VIEW_CHANNEL"
	needHistory = "READ_HISTORY"
	needPublish = "PUBLISH_GLINTS"
	needManage  = "MANAGE_GLINTS"
	needConnect = "CONNECT_VOICE"
	// mediaURLTTL bounds how long a signed media URL works after the ACL check.
	mediaURLTTL = 15 * time.Minute
)

// Service holds the ports.
type Service struct {
	Store       ports.Store
	Users       ports.Users
	Communities ports.Communities
	// Collections stores Collabs and Trails (M4).
	Collections ports.Collections
	// Discovery is optional: without it (or when it fails) Flow is newest-first.
	Discovery ports.Discovery
	Objects   ports.Objects
	Now       func() time.Time

	// Viewer-independent reads: everyone who opens the same Glint or the same
	// Flow page at the same moment shares one read. The results are shared, so
	// they are never modified; the ACL and the viewer's own state are applied
	// per caller afterwards.
	rows  coalesce.Group[[]glint.Glint]
	pages coalesce.Group[[]uuid.UUID]
}

// glints loads Glints for reading (shared: do not modify). Writes read
// through Store instead.
func (s *Service) glints(ctx context.Context, ids []uuid.UUID) ([]glint.Glint, error) {
	key := make([]byte, 0, 16*len(ids))
	for _, id := range ids {
		key = append(key, id[:]...)
	}
	return s.rows.Do(ctx, string(key), func(ctx context.Context) ([]glint.Glint, error) { return s.Store.GetGlints(ctx, ids) })
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Principal is the verified caller.
type Principal struct{ Issuer, Subject string }

func (s *Service) actor(ctx context.Context, p Principal) (uuid.UUID, error) {
	id, err := s.Users.Resolve(ctx, p.Issuer, p.Subject)
	switch {
	case errors.Is(err, ports.ErrInactive):
		return uuid.Nil, ErrForbidden
	case err != nil:
		return uuid.Nil, ErrUnavailable
	}
	return id, nil
}

func fail(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ports.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, ports.ErrConflict):
		return ErrConflict
	case errors.Is(err, ports.ErrLimit):
		return ErrLimit
	case errors.Is(err, ports.ErrUnavailable):
		return ErrUnavailable
	}
	return err
}

// ---------------------------------------------------------------------------
// Visibility

// visible decides, in a bounded number of authority calls, which of gs the
// viewer may see: one blocks call, one follows call, one channel batch, one
// public-communities call, one membership check per distinct community and
// one friendship check per distinct FRIENDS author.
func (s *Service) visible(ctx context.Context, viewer uuid.UUID, gs []glint.Glint) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(gs))
	now := s.now()
	var authors, followAuthors, friendAuthors, channels, communities []uuid.UUID
	seenA, seenF, seenFr, seenCh, seenC := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	add := func(list *[]uuid.UUID, seen map[uuid.UUID]bool, id uuid.UUID) {
		if !seen[id] {
			seen[id] = true
			*list = append(*list, id)
		}
	}
	cand := make([]glint.Glint, 0, len(gs))
	for _, g := range gs {
		if g.AuthorID == viewer {
			out[g.ID] = !glint.Gone(g.State) && g.ModerationState != "REMOVED"
			continue
		}
		if g.State != glint.StatePublished || g.ModerationState == "REMOVED" || (g.ExpiresAt != nil && !g.ExpiresAt.After(now)) {
			continue
		}
		cand = append(cand, g)
		add(&authors, seenA, g.AuthorID)
		switch g.Origin {
		case glint.OriginPersonal:
			if g.Audience == glint.AudienceFollowers {
				add(&followAuthors, seenF, g.AuthorID)
			}
			if g.Audience == glint.AudienceFriends {
				add(&friendAuthors, seenFr, g.AuthorID)
			}
		case glint.OriginCommunity:
			add(&communities, seenC, *g.CommunityID)
		case glint.OriginChannel:
			add(&channels, seenCh, *g.ChannelID)
		}
	}
	if len(cand) == 0 {
		return out, nil
	}
	blocked, err := s.Users.Blocked(ctx, viewer, authors)
	if err != nil {
		return nil, ErrUnavailable
	}
	following := map[uuid.UUID]bool{}
	if len(followAuthors) > 0 {
		if following, err = s.Users.Following(ctx, viewer, followAuthors); err != nil {
			return nil, ErrUnavailable
		}
	}
	friends := map[uuid.UUID]bool{}
	for _, a := range friendAuthors {
		if blocked[a] {
			continue
		}
		ok, err := s.Users.Friends(ctx, viewer, a)
		if err != nil {
			return nil, ErrUnavailable
		}
		friends[a] = ok
	}
	chans := map[uuid.UUID]ports.ChannelDecision{}
	for i := 0; i < len(channels); i += 100 {
		part := channels[i:min(i+100, len(channels))]
		got, err := s.Communities.Channels(ctx, viewer, part, []string{needRead, needHistory})
		if err != nil {
			return nil, ErrUnavailable
		}
		for k, v := range got {
			chans[k] = v
		}
	}
	member := map[uuid.UUID]bool{}
	public := map[uuid.UUID]bool{}
	if len(communities) > 0 {
		if public, err = s.Communities.Public(ctx, communities); err != nil {
			return nil, ErrUnavailable
		}
		for _, c := range communities {
			ok, err := s.Communities.Community(ctx, viewer, c, nil)
			if err != nil {
				return nil, ErrUnavailable
			}
			member[c] = ok
		}
	}
	for _, g := range cand {
		if blocked[g.AuthorID] {
			continue
		}
		ok := false
		switch g.Origin {
		case glint.OriginPersonal:
			switch g.Audience {
			case glint.AudiencePublic:
				ok = true
			case glint.AudienceFollowers:
				ok = following[g.AuthorID]
			case glint.AudienceFriends:
				ok = friends[g.AuthorID]
			}
		case glint.OriginCommunity:
			ok = member[*g.CommunityID] || (g.Audience == glint.AudiencePublic && public[*g.CommunityID])
		case glint.OriginChannel:
			d := chans[*g.ChannelID]
			// The channel must still belong to the Glint's community.
			ok = d.Allowed && d.CommunityID == *g.CommunityID
		}
		out[g.ID] = ok
	}
	return s.remixGate(ctx, viewer, gs, out)
}

// remixGate: a REMIX shows its parent's media, so it stays visible only while
// the viewer may see the parent and the parent's author still allows remixes
// (design §3.3: revoke or deletion hides the child). The author keeps seeing
// their own remix. Recursion is bounded by MaxRelayDepth.
func (s *Service) remixGate(ctx context.Context, viewer uuid.UUID, gs []glint.Glint, out map[uuid.UUID]bool) (map[uuid.UUID]bool, error) {
	var parents []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, g := range gs {
		if out[g.ID] && g.AuthorID != viewer && g.ParentID != nil && g.RelayKind != nil && *g.RelayKind == glint.RelayKindRemix && !seen[*g.ParentID] {
			seen[*g.ParentID] = true
			parents = append(parents, *g.ParentID)
		}
	}
	if len(parents) == 0 {
		return out, nil
	}
	pgs, err := s.glints(ctx, parents)
	if err != nil {
		return nil, fail(err)
	}
	pv, err := s.visible(ctx, viewer, pgs)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]glint.Glint, len(pgs))
	for _, p := range pgs {
		byID[p.ID] = p
	}
	for _, g := range gs {
		if !out[g.ID] || g.AuthorID == viewer || g.ParentID == nil || g.RelayKind == nil || *g.RelayKind != glint.RelayKindRemix {
			continue
		}
		p, ok := byID[*g.ParentID]
		out[g.ID] = ok && pv[p.ID] && p.AllowRemix
	}
	return out, nil
}

// load returns the visible Glints of ids in order.
func (s *Service) load(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) ([]glint.Glint, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	gs, err := s.glints(ctx, ids)
	if err != nil {
		return nil, fail(err)
	}
	return s.seen(ctx, viewer, ids, gs)
}

// seen keeps the Glints of gs the viewer may see, in the order of ids.
func (s *Service) seen(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID, gs []glint.Glint) ([]glint.Glint, error) {
	vis, err := s.visible(ctx, viewer, gs)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]glint.Glint, len(gs))
	for _, g := range gs {
		byID[g.ID] = g
	}
	out := make([]glint.Glint, 0, len(ids))
	for _, id := range ids {
		if g, ok := byID[id]; ok && vis[id] {
			out = append(out, g)
		}
	}
	return out, nil
}

// one loads a single Glint the viewer may see (404 otherwise, never 403:
// existence of a private Glint is not revealed).
func (s *Service) one(ctx context.Context, viewer, id uuid.UUID) (glint.Glint, error) {
	gs, err := s.load(ctx, viewer, []uuid.UUID{id})
	if err != nil {
		return glint.Glint{}, err
	}
	if len(gs) == 0 {
		return glint.Glint{}, ErrNotFound
	}
	return gs[0], nil
}

// ---------------------------------------------------------------------------
// Views

// View is one Glint as the viewer sees it.
type View struct {
	Glint      glint.Glint
	MyReacts   []string
	Bookmarked bool
	MyVote     *int
	Media      []MediaView
	Placement  *ports.Placement
	CanManage  bool
	// Parent is the Glint this one relays, when the viewer may see it.
	// ParentUnavailable: there is a parent the viewer may not see (no metadata).
	Parent            *View
	ParentUnavailable bool
}

// MediaView carries signed, short-lived URLs of READY renditions.
type MediaView struct {
	glint.Media
	URLs      map[string]string
	PosterURL string
}

func (s *Service) views(ctx context.Context, viewer uuid.UUID, gs []glint.Glint) ([]View, error) {
	vs, err := s.viewsOf(ctx, viewer, gs)
	if err != nil || len(vs) == 0 {
		return vs, err
	}
	var parents []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, g := range gs {
		if g.ParentID != nil && !seen[*g.ParentID] {
			seen[*g.ParentID] = true
			parents = append(parents, *g.ParentID)
		}
	}
	if len(parents) == 0 {
		return vs, nil
	}
	pgs, err := s.load(ctx, viewer, parents)
	if err != nil {
		return nil, err
	}
	pvs, err := s.viewsOf(ctx, viewer, pgs)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]*View, len(pvs))
	for i := range pvs {
		byID[pvs[i].Glint.ID] = &pvs[i]
	}
	for i := range vs {
		if pid := vs[i].Glint.ParentID; pid != nil {
			if p, ok := byID[*pid]; ok {
				vs[i].Parent = p
			} else {
				vs[i].ParentUnavailable = true
			}
		}
	}
	return vs, nil
}

// viewsOf builds views without parents (a parent never embeds its own parent).
func (s *Service) viewsOf(ctx context.Context, viewer uuid.UUID, gs []glint.Glint) ([]View, error) {
	if len(gs) == 0 {
		return []View{}, nil
	}
	ids := make([]uuid.UUID, len(gs))
	for i, g := range gs {
		ids[i] = g.ID
	}
	mine, err := s.Store.Mine(ctx, viewer, ids)
	if err != nil {
		return nil, fail(err)
	}
	out := make([]View, len(gs))
	for i, g := range gs {
		v := View{Glint: g, MyReacts: mine.Reactions[g.ID], Bookmarked: mine.Bookmarks[g.ID]}
		if n, ok := mine.Votes[g.ID]; ok {
			v.MyVote = &n
		}
		if v.MyReacts == nil {
			v.MyReacts = []string{}
		}
		for _, m := range g.Media {
			mv := MediaView{Media: m, URLs: map[string]string{}}
			if s.Objects != nil {
				for _, r := range m.Renditions {
					if u, err := s.Objects.PresignAsset(ctx, r.ObjectKey, r.ContentType, mediaURLTTL); err == nil {
						mv.URLs[r.Profile] = u
					}
				}
				if m.PosterKey != nil {
					if u, err := s.Objects.PresignAsset(ctx, *m.PosterKey, "image/jpeg", mediaURLTTL); err == nil {
						mv.PosterURL = u
					}
				}
			}
			v.Media = append(v.Media, mv)
		}
		out[i] = v
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Composer

// CreateInput is a draft from the composer. Origin is a request; the server
// resolves the channel's community itself and checks the permission.
type CreateInput struct {
	Principal
	Origin        string
	CommunityID   *uuid.UUID
	ChannelID     *uuid.UUID
	Format        string
	Title         string
	Caption       string
	Audience      string
	Discoverable  bool
	AllowComments *bool
	ExpiresAt     *time.Time
	Topics        []string
	Media         []ports.NewMedia
	Poll          []string
	// Relay (M4): answer ParentID; RelayKind RELAY (default) or REMIX.
	ParentID   *uuid.UUID
	RelayKind  string
	AllowRelay bool
	AllowRemix bool
	// Drop-In (M4): VOICE_CHANNEL of the Glint's own community.
	CTAType   string
	CTATarget *uuid.UUID
}

// Create validates, checks the publish permission at the destination and
// stores a DRAFT.
func (s *Service) Create(ctx context.Context, in CreateInput) (View, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return View{}, err
	}
	if !glint.ValidFormat(in.Format) {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrFormat)
	}
	if in.Audience == "" {
		in.Audience = glint.DefaultAudience(in.Origin)
	}
	if !glint.AudienceAllowed(in.Origin, in.Audience) {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrAudience)
	}
	title := strings.TrimSpace(in.Title)
	if err := glint.CheckText(in.Format, title, in.Caption); err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	topics, err := glint.NormalizeTopics(in.Topics)
	if err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := glint.CheckPoll(in.Format, in.Poll); err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	now := s.now()
	if err := glint.CheckExpiry(in.ExpiresAt, now); err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	// Media: owned, uploaded, kinds match the format.
	kinds := make([]string, 0, len(in.Media))
	seen := map[uuid.UUID]bool{}
	for _, m := range in.Media {
		if seen[m.AssetID] {
			return View{}, fmt.Errorf("%w: duplicate media", ErrInvalid)
		}
		seen[m.AssetID] = true
		a, err := s.Store.GetAsset(ctx, m.AssetID)
		if err != nil || a.OwnerID != me || a.State == "PENDING_UPLOAD" || a.State == "FAILED" || a.State == "REJECTED" || a.State == "DELETED" {
			return View{}, fmt.Errorf("%w: media not usable", ErrInvalid)
		}
		if m.AltText != nil && len([]rune(*m.AltText)) > glint.MaxAltText {
			return View{}, fmt.Errorf("%w: alt text too long", ErrInvalid)
		}
		kinds = append(kinds, a.Kind)
	}
	if err := glint.CheckMedia(in.Format, kinds); err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	ng := ports.NewGlint{
		ID: uuid.Must(uuid.NewV7()), AuthorID: me, Origin: in.Origin, Format: in.Format,
		Caption: in.Caption, Audience: in.Audience, AllowComments: true, ExpiresAt: in.ExpiresAt,
		Topics: topics, Media: in.Media, Poll: in.Poll, Now: now,
	}
	if title != "" {
		ng.Title = &title
	}
	if in.AllowComments != nil {
		ng.AllowComments = *in.AllowComments
	}
	switch in.Origin {
	case glint.OriginPersonal:
		if in.CommunityID != nil || in.ChannelID != nil {
			return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrOrigin)
		}
		ng.Discoverable = in.Discoverable && in.Audience == glint.AudiencePublic
	case glint.OriginCommunity:
		if in.CommunityID == nil || in.ChannelID != nil {
			return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrOrigin)
		}
		ok, err := s.Communities.Community(ctx, me, *in.CommunityID, []string{needPublish})
		if err != nil {
			return View{}, ErrUnavailable
		}
		if !ok {
			return View{}, ErrForbidden
		}
		if in.Audience == glint.AudiencePublic {
			pub, err := s.Communities.Public(ctx, []uuid.UUID{*in.CommunityID})
			if err != nil {
				return View{}, ErrUnavailable
			}
			// A private / unlisted community never publishes to everyone.
			if !pub[*in.CommunityID] {
				return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrAudience)
			}
			ng.Discoverable = in.Discoverable
		}
		ng.CommunityID = in.CommunityID
	case glint.OriginChannel:
		if in.ChannelID == nil {
			return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrOrigin)
		}
		got, err := s.Communities.Channels(ctx, me, []uuid.UUID{*in.ChannelID}, []string{needRead, needPublish})
		if err != nil {
			return View{}, ErrUnavailable
		}
		d := got[*in.ChannelID]
		if !d.Allowed {
			return View{}, ErrForbidden
		}
		// The server's ancestry wins over whatever the client sent.
		if in.CommunityID != nil && *in.CommunityID != d.CommunityID {
			return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrOrigin)
		}
		cid := d.CommunityID
		ng.CommunityID, ng.ChannelID = &cid, in.ChannelID
	default:
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrOrigin)
	}
	ng.AllowRelay = in.AllowRelay
	ng.AllowRemix = in.AllowRelay && in.AllowRemix
	if err := s.relayLink(ctx, me, in, &ng); err != nil {
		return View{}, err
	}
	if err := s.dropIn(ctx, me, in, &ng); err != nil {
		return View{}, err
	}
	g, err := s.Store.CreateGlint(ctx, ng)
	if err != nil {
		return View{}, fail(err)
	}
	vs, err := s.views(ctx, me, []glint.Glint{g})
	if err != nil {
		return View{}, err
	}
	return vs[0], nil
}

// relayLink validates a Relay / Remix: the parent must be published and
// visible to the author, allow relays (and remixes for a REMIX) unless it is
// the author's own, and stay within MaxRelayDepth. The link is immutable, so
// a cycle cannot form.
func (s *Service) relayLink(ctx context.Context, me uuid.UUID, in CreateInput, ng *ports.NewGlint) error {
	if in.ParentID == nil {
		if in.RelayKind != "" {
			return fmt.Errorf("%w: relay kind without parent", ErrInvalid)
		}
		return nil
	}
	kind := in.RelayKind
	if kind == "" {
		kind = glint.RelayKindRelay
	}
	if !glint.ValidRelayKind(kind) {
		return fmt.Errorf("%w: relay kind", ErrInvalid)
	}
	parent, err := s.one(ctx, me, *in.ParentID)
	if err != nil {
		return err
	}
	if parent.State != glint.StatePublished {
		return ErrNotFound
	}
	own := parent.AuthorID == me
	if !own && (!parent.AllowRelay || (kind == glint.RelayKindRemix && !parent.AllowRemix)) {
		return ErrForbidden
	}
	if parent.RelayDepth+1 > glint.MaxRelayDepth {
		return fmt.Errorf("%w: relay chain too deep", ErrInvalid)
	}
	root := parent.ID
	if parent.RootID != nil {
		root = *parent.RootID
	}
	ng.ParentID, ng.RootID, ng.RelayKind, ng.RelayDepth = &parent.ID, &root, &kind, parent.RelayDepth+1
	return nil
}

// dropIn validates a call to action: a voice room of the Glint's own
// community the author may join. Personal Glints never point into a
// community, and Live arrives with Broadcast Control (M5).
func (s *Service) dropIn(ctx context.Context, me uuid.UUID, in CreateInput, ng *ports.NewGlint) error {
	if in.CTAType == "" && in.CTATarget == nil {
		return nil
	}
	if in.CTAType != glint.CTAVoice || in.CTATarget == nil || ng.CommunityID == nil {
		return fmt.Errorf("%w: call to action", ErrInvalid)
	}
	got, err := s.Communities.Channels(ctx, me, []uuid.UUID{*in.CTATarget}, []string{needRead, needConnect})
	if err != nil {
		return ErrUnavailable
	}
	d := got[*in.CTATarget]
	if !d.Allowed || d.CommunityID != *ng.CommunityID {
		return ErrForbidden
	}
	t := glint.CTAVoice
	ng.CTAType, ng.CTATarget = &t, in.CTATarget
	return nil
}

// mayPublishAgain re-checks the destination permission at publish time.
func (s *Service) mayPublishAgain(ctx context.Context, me uuid.UUID, g glint.Glint) error {
	switch g.Origin {
	case glint.OriginCommunity:
		ok, err := s.Communities.Community(ctx, me, *g.CommunityID, []string{needPublish})
		if err != nil {
			return ErrUnavailable
		}
		if !ok {
			return ErrForbidden
		}
	case glint.OriginChannel:
		got, err := s.Communities.Channels(ctx, me, []uuid.UUID{*g.ChannelID}, []string{needRead, needPublish})
		if err != nil {
			return ErrUnavailable
		}
		if d := got[*g.ChannelID]; !d.Allowed || d.CommunityID != *g.CommunityID {
			return ErrForbidden
		}
	}
	return nil
}

func (s *Service) ownGlint(ctx context.Context, me, id uuid.UUID) (glint.Glint, error) {
	g, err := s.Store.GetGlint(ctx, id)
	if err != nil {
		return glint.Glint{}, fail(err)
	}
	if g.AuthorID != me || glint.Gone(g.State) {
		return glint.Glint{}, ErrNotFound
	}
	return g, nil
}

// Publish requests publication (PUBLISHED now, or PROCESSING until media is READY).
func (s *Service) Publish(ctx context.Context, p Principal, id uuid.UUID, version int64) (View, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return View{}, err
	}
	g, err := s.ownGlint(ctx, me, id)
	if err != nil {
		return View{}, err
	}
	if !glint.Publishable(g.State) {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrState)
	}
	for _, m := range g.Media {
		if m.State == "FAILED" || m.State == "REJECTED" || m.State == "DELETED" {
			return View{}, ErrNotReady
		}
	}
	if err := s.mayPublishAgain(ctx, me, g); err != nil {
		return View{}, err
	}
	g, err = s.Store.RequestPublish(ctx, id, version, s.now())
	if err != nil {
		return View{}, fail(err)
	}
	vs, err := s.views(ctx, me, []glint.Glint{g})
	if err != nil {
		return View{}, err
	}
	return vs[0], nil
}

// PatchInput edits a Glint the caller wrote.
type PatchInput struct {
	Principal
	ID      uuid.UUID
	Version int64
	Patch   ports.GlintPatch
}

// Patch edits caption, title, topics and flags (optimistic version).
func (s *Service) Patch(ctx context.Context, in PatchInput) (View, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return View{}, err
	}
	g, err := s.ownGlint(ctx, me, in.ID)
	if err != nil {
		return View{}, err
	}
	if !glint.Editable(g.State) {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, glint.ErrState)
	}
	title, caption := "", g.Caption
	if g.Title != nil {
		title = *g.Title
	}
	if in.Patch.Title != nil {
		title = strings.TrimSpace(*in.Patch.Title)
		in.Patch.Title = &title
		in.Patch.ClearTitle = title == ""
	}
	if in.Patch.Caption != nil {
		caption = *in.Patch.Caption
	}
	if err := glint.CheckText(g.Format, title, caption); err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if in.Patch.Topics != nil {
		t, err := glint.NormalizeTopics(in.Patch.Topics)
		if err != nil {
			return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		in.Patch.Topics = t
	}
	if in.Patch.Discoverable != nil && *in.Patch.Discoverable && g.Audience != glint.AudiencePublic {
		return View{}, fmt.Errorf("%w: only PUBLIC Glints can be discoverable", ErrInvalid)
	}
	g, err = s.Store.PatchGlint(ctx, in.ID, in.Version, in.Patch, s.now())
	if err != nil {
		return View{}, fail(err)
	}
	vs, err := s.views(ctx, me, []glint.Glint{g})
	if err != nil {
		return View{}, err
	}
	return vs[0], nil
}

// mayManage reports MANAGE_GLINTS over a Glint's origin.
func (s *Service) mayManage(ctx context.Context, me uuid.UUID, g glint.Glint) (bool, error) {
	switch g.Origin {
	case glint.OriginCommunity:
		ok, err := s.Communities.Community(ctx, me, *g.CommunityID, []string{needManage})
		if err != nil {
			return false, ErrUnavailable
		}
		return ok, nil
	case glint.OriginChannel:
		got, err := s.Communities.Channels(ctx, me, []uuid.UUID{*g.ChannelID}, []string{needRead, needManage})
		if err != nil {
			return false, ErrUnavailable
		}
		d := got[*g.ChannelID]
		return d.Allowed && d.CommunityID == *g.CommunityID, nil
	}
	return false, nil
}

// Delete: the author deletes; a MANAGE_GLINTS holder removes.
func (s *Service) Delete(ctx context.Context, p Principal, id uuid.UUID) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	g, err := s.Store.GetGlint(ctx, id)
	if err != nil {
		return fail(err)
	}
	if glint.Gone(g.State) {
		return ErrNotFound
	}
	state := glint.StateDeleted
	if g.AuthorID != me {
		// A manager must also be able to see it: no blind removal by id.
		if _, err := s.one(ctx, me, id); err != nil {
			return err
		}
		ok, err := s.mayManage(ctx, me, g)
		if err != nil {
			return err
		}
		if !ok {
			return ErrForbidden
		}
		state = glint.StateRemoved
	}
	_, err = s.Store.SetGone(ctx, id, state, me, s.now())
	return fail(err)
}

// Get returns one visible Glint.
func (s *Service) Get(ctx context.Context, p Principal, id uuid.UUID) (View, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return View{}, err
	}
	g, err := s.one(ctx, me, id)
	if err != nil {
		return View{}, err
	}
	vs, err := s.views(ctx, me, []glint.Glint{g})
	if err != nil {
		return View{}, err
	}
	if g.AuthorID != me && g.Origin != glint.OriginPersonal {
		vs[0].CanManage, _ = s.mayManage(ctx, me, g)
	}
	return vs[0], nil
}
