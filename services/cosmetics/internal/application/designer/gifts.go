package designer

import (
	"context"
	"fmt"
	"strings"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

// Gift listing bounds (match commerce.gift_definitions).
const (
	MinGiftPrice = 1
	MaxGiftPrice = 100000
)

var giftTiers = map[string]bool{"SMALL": true, "MEDIUM": true, "LARGE": true, "EPIC": true}

// GiftEffects lists the designer-authored Live gift effects (any status).
func (s *Service) GiftEffects(ctx context.Context, issuer, subject string) ([]ports.DesignerGiftEffect, error) {
	if _, err := s.designer(ctx, issuer, subject); err != nil {
		return nil, err
	}
	gs, err := s.Store.DesignerGiftEffects(ctx)
	return gs, mapErr(err)
}

// SaveGiftEffect creates or edits a Live gift effect and its Flares price
// (GL-ADR-042). Commerce picks published ones up on its next catalog sync.
func (s *Service) SaveGiftEffect(ctx context.Context, issuer, subject string, in ports.GiftEffectInput) (ports.DesignerGiftEffect, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.DesignerGiftEffect{}, err
	}
	if in.Slug != "" && !domain.IsDesignerSlug(in.Slug) {
		return ports.DesignerGiftEffect{}, ErrNotFound
	}
	in.NameEN, in.NameVI = strings.TrimSpace(in.NameEN), strings.TrimSpace(in.NameVI)
	if in.Price < MinGiftPrice || in.Price > MaxGiftPrice {
		return ports.DesignerGiftEffect{}, fmt.Errorf("%w: price must be %d..%d Coins", ErrInvalidInput, MinGiftPrice, MaxGiftPrice)
	}
	if !giftTiers[in.Tier] {
		return ports.DesignerGiftEffect{}, fmt.Errorf("%w: unknown tier", ErrInvalidInput)
	}
	// Only a LEGENDARY gift is announced on every live, so only it has a banner.
	if in.Render.Banner != nil && in.Rarity != "LEGENDARY" {
		return ports.DesignerGiftEffect{}, fmt.Errorf("%w: a banner is for LEGENDARY gifts", ErrInvalidInput)
	}
	// Gift effects never shake the screen or take it over (slot "" is not an entrance).
	for _, err := range []error{domain.ValidateNames(in.NameEN, in.NameVI), domain.ValidateRarity(in.Rarity), in.Render.Validate(),
		domain.ValidatePremium("", in.Rarity, in.Render)} {
		if err != nil {
			return ports.DesignerGiftEffect{}, mapErr(err)
		}
	}
	g, err := s.Store.SaveGiftEffect(ctx, uid, in)
	return g, mapErr(err)
}

// PublishGiftEffect offers a gift effect (DRAFT or RETIRED → PUBLISHED).
func (s *Service) PublishGiftEffect(ctx context.Context, issuer, subject, slug string, expected int64) (ports.DesignerGiftEffect, error) {
	return s.giftStatus(ctx, issuer, subject, slug, "PUBLISHED", expected)
}

// RetireGiftEffect stops offering it; sent gifts keep replaying their revision.
func (s *Service) RetireGiftEffect(ctx context.Context, issuer, subject, slug string, expected int64) (ports.DesignerGiftEffect, error) {
	return s.giftStatus(ctx, issuer, subject, slug, "RETIRED", expected)
}

func (s *Service) giftStatus(ctx context.Context, issuer, subject, slug, status string, expected int64) (ports.DesignerGiftEffect, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.DesignerGiftEffect{}, err
	}
	if !domain.IsDesignerSlug(slug) {
		return ports.DesignerGiftEffect{}, ErrNotFound
	}
	g, err := s.Store.SetGiftEffectStatus(ctx, uid, slug, status, expected)
	return g, mapErr(err)
}
