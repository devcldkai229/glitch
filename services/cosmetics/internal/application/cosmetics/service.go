// Package cosmetics holds the cosmetics use cases (GL-ADR-034): catalog,
// launch-gift claims, inventory, loadout edits, decorated sets, the public
// loadout projection and the two realtime effect triggers.
package cosmetics

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Errors mapped by the HTTP adapter.
var (
	ErrInvalidInput = errors.New("cosmetics: invalid input")
	ErrNotFound     = errors.New("cosmetics: not found")
	ErrForbidden    = errors.New("cosmetics: forbidden")
	ErrConflict     = errors.New("cosmetics: version conflict")
	ErrInactive     = errors.New("cosmetics: inactive account")
	ErrUnavailable  = errors.New("cosmetics: unavailable")
	// ErrNotForSale: a priced pack, or an item sold only inside a pack, cannot
	// be claimed as a gift (Commerce is not live yet).
	ErrNotForSale = errors.New("cosmetics: not for sale yet")
)

// MissingItemsError lists the set items the user does not own yet.
type MissingItemsError struct{ Items []string }

func (e *MissingItemsError) Error() string {
	return fmt.Sprintf("cosmetics: %d items not owned", len(e.Items))
}

// Limits and effect policy (GL-ADR-034 §effects).
const (
	MaxClaim         = 70
	MaxBatchLoadouts = 100
	EntranceCooldown = 5 * time.Minute
	// FirstMessageWindow approximates one online epoch: the first message in a
	// channel plays at most once per window.
	FirstMessageWindow = time.Hour
	// FirstMessageCooldown is the hard per-community spam guard.
	FirstMessageCooldown = 30 * time.Second
	// FirstMessageMaxAge: a trigger request for an older message is refused.
	FirstMessageMaxAge = 2 * time.Minute
	TriggerTTL         = 8 * time.Second
	// VoiceJoinCooldown: one voice-join entrance per (user, voice channel).
	VoiceJoinCooldown = 2 * time.Minute
	// CatalogTTL bounds how stale another instance's cached catalog can be
	// after a Designer Studio publish (this instance drops its cache at once).
	CatalogTTL = 60 * time.Second
)

// Service wires the ports.
type Service struct {
	Store     ports.Store
	Users     ports.UserResolver
	Community ports.Community
	Messages  ports.Messages
	Effects   ports.Effects
	Voice     ports.Voice // nil: voice-join entrances are off
	Now       func() time.Time

	mu       sync.Mutex
	catalog  *ports.CatalogView
	cachedAt time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) actor(ctx context.Context, issuer, subject string) (uuid.UUID, error) {
	id, err := s.Users.Resolve(ctx, issuer, subject)
	switch {
	case errors.Is(err, ports.ErrInactive):
		return uuid.Nil, ErrInactive
	case err != nil:
		return uuid.Nil, ErrUnavailable
	}
	return id, nil
}

// Catalog returns the catalog, cached in process for CatalogTTL (it changes
// at sync and on a Designer Studio publish or retire).
func (s *Service) Catalog(ctx context.Context) (ports.CatalogView, error) {
	s.mu.Lock()
	c := s.catalog
	fresh := c != nil && s.now().Sub(s.cachedAt) < CatalogTTL
	s.mu.Unlock()
	if fresh {
		return *c, nil
	}
	v, err := s.Store.Catalog(ctx)
	if err != nil {
		return v, err
	}
	s.mu.Lock()
	s.catalog = &v
	s.cachedAt = s.now()
	s.mu.Unlock()
	return v, nil
}

// ResetCatalogCache drops the cached catalog (after a sync).
func (s *Service) ResetCatalogCache() {
	s.mu.Lock()
	s.catalog = nil
	s.mu.Unlock()
}

// Inventory lists the caller's items.
func (s *Service) Inventory(ctx context.Context, issuer, subject string) ([]ports.Owned, error) {
	uid, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return nil, err
	}
	return s.Store.Inventory(ctx, uid)
}

// Claim grants launch-gift items (by slug, or every item of a decorated set).
// Idempotent: owned items are skipped. Nothing is charged (Commerce is a later phase).
func (s *Service) Claim(ctx context.Context, issuer, subject string, items []string, set string) ([]string, error) {
	uid, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return nil, err
	}
	cat, err := s.Catalog(ctx)
	if err != nil {
		return nil, err
	}
	// Designer items are offered inside packs only: no single-item gift.
	designer := map[string]bool{}
	for _, it := range cat.Items {
		if it.Origin == "DESIGNER" {
			designer[it.Slug] = true
		}
	}
	for _, slug := range items {
		if designer[slug] {
			return nil, ErrNotForSale
		}
	}
	if set != "" {
		found := false
		for _, st := range cat.Sets {
			if st.Slug == set {
				found = true
				if st.Price.Priced() {
					return nil, ErrNotForSale
				}
				for _, slug := range st.Slots {
					items = append(items, slug)
				}
			}
		}
		if !found {
			return nil, ErrNotFound
		}
	}
	items = dedupe(items)
	if len(items) == 0 || len(items) > MaxClaim {
		return nil, ErrInvalidInput
	}
	granted, err := s.Store.GrantLaunchGifts(ctx, uid, items)
	if errors.Is(err, ports.ErrNotFound) {
		return nil, ErrNotFound
	}
	return granted, err
}

// Loadout returns the caller's loadout.
func (s *Service) Loadout(ctx context.Context, issuer, subject string) (ports.Loadout, error) {
	uid, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return ports.Loadout{}, err
	}
	return s.Store.Loadout(ctx, uid)
}

// SetLoadout applies slot changes (item "" clears a slot), all or nothing.
func (s *Service) SetLoadout(ctx context.Context, issuer, subject string, expected int64, changes []domain.Change) (ports.Loadout, error) {
	uid, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return ports.Loadout{}, err
	}
	if len(changes) == 0 {
		return ports.Loadout{}, ErrInvalidInput
	}
	return s.apply(ctx, uid, expected, changes, "loadout.update")
}

// ApplySet equips every slot of a decorated set the caller fully owns.
func (s *Service) ApplySet(ctx context.Context, issuer, subject string, expected int64, set string) (ports.Loadout, error) {
	uid, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return ports.Loadout{}, err
	}
	cat, err := s.Catalog(ctx)
	if err != nil {
		return ports.Loadout{}, err
	}
	var changes []domain.Change
	for _, st := range cat.Sets {
		if st.Slug == set {
			for slot, item := range st.Slots {
				changes = append(changes, domain.Change{Slot: slot, Item: item})
			}
		}
	}
	if len(changes) == 0 {
		return ports.Loadout{}, ErrNotFound
	}
	return s.apply(ctx, uid, expected, changes, "loadout.apply_set")
}

func (s *Service) apply(ctx context.Context, uid uuid.UUID, expected int64, changes []domain.Change, action string) (ports.Loadout, error) {
	l, err := s.Store.ApplyLoadout(ctx, uid, expected, changes, action, func(items map[string]domain.Item, owned map[string]bool) ([]domain.Change, error) {
		var missing []string
		for _, c := range changes {
			if c.Item != "" && items[c.Item].Slug != "" && !owned[c.Item] {
				missing = append(missing, c.Item)
			}
		}
		if len(missing) > 0 && action == "loadout.apply_set" {
			return nil, &MissingItemsError{Items: domain.Missing(missing, nil)}
		}
		return domain.Plan(changes, items, owned)
	})
	var pe *domain.PlanError
	var me *MissingItemsError
	switch {
	case errors.As(err, &me):
		return ports.Loadout{}, err
	case errors.Is(err, ports.ErrConflict):
		return ports.Loadout{}, ErrConflict
	case errors.As(err, &pe):
		if errors.Is(pe.Err, domain.ErrNotOwned) {
			return ports.Loadout{}, &MissingItemsError{Items: []string{pe.Item}}
		}
		return ports.Loadout{}, fmt.Errorf("%w: %v", ErrInvalidInput, pe)
	case errors.Is(err, domain.ErrTooMany):
		return ports.Loadout{}, ErrInvalidInput
	}
	return l, err
}

// Loadouts is the public loadout projection for up to 100 users (what
// others see on avatars, names and profile cards).
func (s *Service) Loadouts(ctx context.Context, issuer, subject string, userIDs []uuid.UUID) ([]ports.Loadout, error) {
	if _, err := s.actor(ctx, issuer, subject); err != nil {
		return nil, err
	}
	userIDs = dedupeIDs(userIDs)
	if len(userIDs) == 0 || len(userIDs) > MaxBatchLoadouts {
		return nil, ErrInvalidInput
	}
	return s.Store.Loadouts(ctx, userIDs)
}

// TriggerResult says whether an effect was sent and why not.
type TriggerResult struct {
	Played bool
	Reason string // played | no_item | cooldown | not_eligible
}

func equipped(l ports.Loadout, slot string) *ports.Equipped {
	for i := range l.Slots {
		if l.Slots[i].Slot == slot {
			return &l.Slots[i]
		}
	}
	return nil
}

// Entrance plays the caller's entrance effect for people currently viewing
// the community (Realtime rt:comm:{id}), at most once per 5 minutes.
func (s *Service) Entrance(ctx context.Context, issuer, subject string, communityID uuid.UUID) (TriggerResult, error) {
	uid, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return TriggerResult{}, err
	}
	ok, err := s.Community.IsMember(ctx, uid, communityID)
	if err != nil {
		return TriggerResult{}, ErrUnavailable
	}
	if !ok {
		return TriggerResult{}, ErrForbidden
	}
	l, err := s.Store.Loadout(ctx, uid)
	if err != nil {
		return TriggerResult{}, err
	}
	eq := equipped(l, domain.SlotEntrance)
	if eq == nil {
		return TriggerResult{Reason: "no_item"}, nil
	}
	claimed, err := s.Effects.Claim(ctx, "fx:enter:"+uid.String()+":"+communityID.String(), EntranceCooldown)
	if err != nil {
		obs.Logf(ctx, "cosmetics: entrance claim: %v", err)
		return TriggerResult{Reason: "unavailable"}, nil // fail closed, never an error for the page
	}
	if !claimed {
		return TriggerResult{Reason: "cooldown"}, nil
	}
	now := s.now()
	t := ports.Trigger{ID: uuid.Must(uuid.NewV7()), Kind: "entrance", UserID: uid, CommunityID: communityID,
		Item: eq.Item, Revision: eq.Revision, Render: eq.Render, ExpiresAt: now.Add(TriggerTTL)}
	if err := s.Effects.Publish(ctx, "rt:comm:"+communityID.String(), t); err != nil {
		obs.Logf(ctx, "cosmetics: entrance publish: %v", err)
		return TriggerResult{Reason: "unavailable"}, nil
	}
	return TriggerResult{Played: true, Reason: "played"}, nil
}

// FirstMessage plays the caller's first-message effect on a message they just
// sent: the message must be committed, theirs, in a community channel and
// recent. One play per (user, channel) per window, plus a per-community
// cooldown; a refused opportunity is consumed, never replayed later.
func (s *Service) FirstMessage(ctx context.Context, issuer, subject string, channelID, messageID uuid.UUID) (TriggerResult, error) {
	uid, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return TriggerResult{}, err
	}
	l, err := s.Store.Loadout(ctx, uid)
	if err != nil {
		return TriggerResult{}, err
	}
	eq := equipped(l, domain.SlotFirstMessage)
	if eq == nil {
		return TriggerResult{Reason: "no_item"}, nil
	}
	ch, err := s.Community.Channel(ctx, channelID)
	if errors.Is(err, ports.ErrNotFound) {
		return TriggerResult{Reason: "not_eligible"}, nil // DMs and unknown channels never play
	}
	if err != nil {
		return TriggerResult{}, ErrUnavailable
	}
	if ch.State != "" && ch.State != "ACTIVE" {
		return TriggerResult{Reason: "not_eligible"}, nil
	}
	msg, err := s.Messages.Get(ctx, messageID)
	if errors.Is(err, ports.ErrNotFound) {
		return TriggerResult{}, ErrNotFound
	}
	if err != nil {
		return TriggerResult{}, ErrUnavailable
	}
	now := s.now()
	if msg.AuthorID != uid || msg.ChannelID != channelID || msg.Deleted || now.Sub(msg.CreatedAt) > FirstMessageMaxAge {
		return TriggerResult{Reason: "not_eligible"}, nil
	}
	first, err := s.Effects.Claim(ctx, "fx:first:"+uid.String()+":"+channelID.String(), FirstMessageWindow)
	if err != nil {
		obs.Logf(ctx, "cosmetics: first-message claim: %v", err)
		return TriggerResult{Reason: "unavailable"}, nil
	}
	if !first {
		return TriggerResult{Reason: "not_eligible"}, nil
	}
	cool, err := s.Effects.Claim(ctx, "fx:firstcd:"+uid.String()+":"+ch.CommunityID.String(), FirstMessageCooldown)
	if err != nil || !cool {
		return TriggerResult{Reason: "cooldown"}, nil
	}
	t := ports.Trigger{ID: uuid.Must(uuid.NewV7()), Kind: "first_message", UserID: uid, CommunityID: ch.CommunityID,
		ChannelID: channelID, MessageID: messageID, Item: eq.Item, Revision: eq.Revision, Render: eq.Render, ExpiresAt: now.Add(TriggerTTL)}
	if err := s.Effects.Publish(ctx, "rt:ch:"+channelID.String(), t); err != nil {
		obs.Logf(ctx, "cosmetics: first-message publish: %v", err)
		return TriggerResult{Reason: "unavailable"}, nil
	}
	return TriggerResult{Played: true, Reason: "played"}, nil
}

// VoiceJoin plays the caller's entrance effect when they join a voice
// channel (GL-ADR-036): Media must confirm the caller is admitted to that
// channel right now, the channel must be a community channel, and one play
// per (user, channel) per cooldown. People viewing the community see it
// (Realtime rt:comm:{id}); the voice stage anchors it on the joiner's tile.
func (s *Service) VoiceJoin(ctx context.Context, issuer, subject string, channelID uuid.UUID) (TriggerResult, error) {
	uid, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return TriggerResult{}, err
	}
	if s.Voice == nil {
		return TriggerResult{Reason: "unavailable"}, nil
	}
	l, err := s.Store.Loadout(ctx, uid)
	if err != nil {
		return TriggerResult{}, err
	}
	eq := equipped(l, domain.SlotEntrance)
	if eq == nil {
		return TriggerResult{Reason: "no_item"}, nil
	}
	v, err := s.Voice.Active(ctx, uid)
	if err != nil {
		return TriggerResult{}, ErrUnavailable
	}
	if !v.Connected || v.ChannelID != channelID {
		return TriggerResult{Reason: "not_eligible"}, nil // not in that room: nothing to celebrate
	}
	ch, err := s.Community.Channel(ctx, channelID)
	if errors.Is(err, ports.ErrNotFound) {
		return TriggerResult{Reason: "not_eligible"}, nil // DM calls never play
	}
	if err != nil {
		return TriggerResult{}, ErrUnavailable
	}
	claimed, err := s.Effects.Claim(ctx, "fx:voice:"+uid.String()+":"+channelID.String(), VoiceJoinCooldown)
	if err != nil {
		obs.Logf(ctx, "cosmetics: voice-join claim: %v", err)
		return TriggerResult{Reason: "unavailable"}, nil
	}
	if !claimed {
		return TriggerResult{Reason: "cooldown"}, nil
	}
	t := ports.Trigger{ID: uuid.Must(uuid.NewV7()), Kind: "voice_join", UserID: uid, CommunityID: ch.CommunityID, ChannelID: channelID,
		Item: eq.Item, Revision: eq.Revision, Render: eq.Render, ExpiresAt: s.now().Add(TriggerTTL)}
	if err := s.Effects.Publish(ctx, "rt:comm:"+ch.CommunityID.String(), t); err != nil {
		obs.Logf(ctx, "cosmetics: voice-join publish: %v", err)
		return TriggerResult{Reason: "unavailable"}, nil
	}
	return TriggerResult{Played: true, Reason: "played"}, nil
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	out := xs[:0:0]
	for _, x := range xs {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func dedupeIDs(xs []uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, x := range xs {
		if x != uuid.Nil && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// GiftEffects lists published Live gift effects at their current revision.
// PackOffer is a pack as Commerce sells it (GL-ADR-057, internal).
func (s *Service) PackOffer(ctx context.Context, slug string, userID uuid.UUID) (ports.PackOffer, error) {
	o, err := s.Store.PackOffer(ctx, slug, userID)
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return o, ErrNotFound
	case err != nil:
		return o, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return o, nil
}

// GrantPack grants a paid pack's items for an order (GL-ADR-057, internal):
// idempotent per order; ErrNotForSale when the pack is not on sale.
func (s *Service) GrantPack(ctx context.Context, slug string, userID, orderID uuid.UUID) (int, error) {
	if slug == "" || userID == uuid.Nil || orderID == uuid.Nil {
		return 0, ErrInvalidInput
	}
	n, err := s.Store.GrantPack(ctx, slug, userID, orderID)
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return 0, ErrNotFound
	case errors.Is(err, ports.ErrInvalid):
		return 0, ErrNotForSale
	case err != nil:
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return n, nil
}

// RevokeOrder undoes the grants of an order whose purchase is being rolled
// back (GL-ADR-058, internal): idempotent; 0 when nothing was granted.
func (s *Service) RevokeOrder(ctx context.Context, userID, orderID uuid.UUID, reason string) (int, error) {
	if userID == uuid.Nil || orderID == uuid.Nil || reason == "" || len(reason) > 64 {
		return 0, ErrInvalidInput
	}
	n, err := s.Store.RevokeOrder(ctx, userID, orderID, reason)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return n, nil
}

func (s *Service) GiftEffects(ctx context.Context) ([]ports.GiftEffect, error) {
	gs, err := s.Store.GiftEffects(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return gs, nil
}

// GiftEffectRevisions reads pinned gift-effect revisions (revoked ones are left out).
func (s *Service) GiftEffectRevisions(ctx context.Context, refs []ports.GiftEffectRef) ([]ports.GiftEffect, error) {
	gs, err := s.Store.GiftEffectRevisions(ctx, refs)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return gs, nil
}
