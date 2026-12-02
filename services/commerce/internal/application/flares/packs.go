package flares

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/saga"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Cosmetic packs bought with Coins (GL-ADR-057). Cosmetics owns the pack and
// its price; Commerce owns the order and the Coins. The purchase is the saga
// packbuy.v1:
//
//	debit_coins  buyer → sales account        compensate: refund (reversing tx)
//	grant_items  Cosmetics grants the items   (idempotent per order; retried)
//	complete     order COMPLETED
//
// A short balance fails the first step (nothing to undo); Cosmetics refusing
// the grant (pack retired meanwhile) fails the second and refunds the Coins.
const PackSaga = "packbuy.v1"

// Errors of a purchase.
var (
	ErrPacksOff     = errors.New("flares: pack sales are not configured")
	ErrNotForSale   = errors.New("flares: this pack is not for sale")
	ErrAlreadyOwned = errors.New("flares: you already own every item of this pack")
)

type packData struct {
	Order uuid.UUID `json:"order"`
	User  uuid.UUID `json:"user"`
	Pack  string    `json:"pack"`
}

// BuyPackInput is POST /v1/pack-orders.
type BuyPackInput struct {
	Principal Principal
	Pack      string
	Key       string
}

// BuyPack places an order at the pack's current Coin price and runs the saga
// in the request (it completes at once unless Cosmetics is slow; then the
// relay finishes it). A retry with the same key returns the same order.
func (s *Service) BuyPack(ctx context.Context, in BuyPackInput) (ports.PackOrder, bool, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return ports.PackOrder{}, false, err
	}
	if s.Packs == nil || s.Sagas == nil {
		return ports.PackOrder{}, false, ErrPacksOff
	}
	if err := flares.CheckKey(in.Key); err != nil {
		return ports.PackOrder{}, false, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	slug := strings.TrimSpace(in.Pack)
	if slug == "" || len(slug) > 128 {
		return ports.PackOrder{}, false, fmt.Errorf("%w: pack", ErrInvalid)
	}
	offer, err := s.Packs.Offer(ctx, slug, me)
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return ports.PackOrder{}, false, ErrNotFound
	case err != nil:
		return ports.PackOrder{}, false, ErrUnavailable
	}
	if offer.Status != "PUBLISHED" || offer.PriceCoins <= 0 {
		return ports.PackOrder{}, false, ErrNotForSale
	}
	o, replay, err := s.Store.CreatePackOrder(ctx, ports.PackOrder{ID: uuid.Must(uuid.NewV7()), UserID: me, Pack: slug,
		PriceCoins: offer.PriceCoins, CreatedAt: s.now()}, in.Key)
	if err != nil {
		return ports.PackOrder{}, false, fail(err)
	}
	if !replay && offer.Items > 0 && offer.Owned >= offer.Items {
		_ = s.Store.FailPack(ctx, o.ID, "ALREADY_OWNED", s.now())
		return ports.PackOrder{}, false, ErrAlreadyOwned
	}
	if o.State == ports.PackPending {
		if _, err := s.Sagas.Start(ctx, PackSaga, o.ID, packData{Order: o.ID, User: me, Pack: slug}); err != nil {
			obs.Logf(ctx, "flares: pack order %s: saga: %v", o.ID, err)
		}
	}
	return s.PackOrder(ctx, in.Principal, o.ID, replay)
}

// PackOrder is the caller's own order as it now stands, with the balance.
func (s *Service) PackOrder(ctx context.Context, p Principal, id uuid.UUID, replay bool) (ports.PackOrder, bool, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ports.PackOrder{}, false, err
	}
	o, err := s.Store.PackOrder(ctx, me, id)
	if err != nil {
		return ports.PackOrder{}, false, fail(err)
	}
	w, err := s.Store.Wallet(ctx, me, "")
	if err != nil {
		return ports.PackOrder{}, false, fail(err)
	}
	o.Balance = w.Balance
	return o, replay, nil
}

// PackDefinition is the purchase saga.
func (s *Service) PackDefinition() saga.Definition {
	decode := func(in *saga.Instance) (packData, error) {
		var d packData
		return d, in.Decode(&d)
	}
	return saga.Definition{Name: PackSaga, Steps: []saga.Step{
		{
			Name:        "debit_coins",
			MaxAttempts: 10,
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				d, err := decode(in)
				if err != nil {
					return saga.Fail(err)
				}
				o, err := s.Store.DebitPack(ctx, d.Order, s.now())
				if err != nil {
					return saga.Retry(err)
				}
				if o.State == ports.PackFailed {
					return saga.Fail(fmt.Errorf("pack order %s", strings.ToLower(o.FailureCode)))
				}
				return saga.Done()
			},
			Compensate: func(ctx context.Context, in *saga.Instance) error {
				d, err := decode(in)
				if err != nil {
					return err
				}
				_, err = s.Store.RefundPack(ctx, d.Order, s.now())
				return err
			},
		},
		{
			Name:        "grant_items",
			MaxAttempts: 12,
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				d, err := decode(in)
				if err != nil {
					return saga.Fail(err)
				}
				switch err := s.Packs.Grant(ctx, d.Pack, d.User, d.Order); {
				case errors.Is(err, ports.ErrNotForSale), errors.Is(err, ports.ErrNotFound):
					return saga.Fail(err) // Cosmetics refused: refund
				case err != nil:
					return saga.Retry(err)
				}
				return saga.Done()
			},
			// Runs when granting gives up too: a grant whose answer was lost
			// may have happened, so it is revoked before the Coins go back.
			Compensate: func(ctx context.Context, in *saga.Instance) error {
				d, err := decode(in)
				if err != nil {
					return err
				}
				return s.Packs.Revoke(ctx, d.User, d.Order, "PACK_REFUNDED")
			},
		},
		{
			// Never undone: the items are granted and the Coins taken; only
			// the order record is left to close (retried, STUCK alert).
			Name:         "complete",
			MaxAttempts:  20,
			RetryForever: true,
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				d, err := decode(in)
				if err != nil {
					return saga.Fail(err)
				}
				if err := s.Store.CompletePack(ctx, d.Order, s.now()); err != nil {
					return saga.Retry(err)
				}
				return saga.Done()
			},
		},
	}, OnEnd: func(ctx context.Context, in *saga.Instance) {
		d, err := decode(in)
		if err != nil {
			return
		}
		switch in.State {
		case saga.Compensated:
			// A debit that never happened leaves the order PENDING: close it
			// (a debited one is REFUNDED by the compensation already).
			_ = s.Store.FailPack(ctx, d.Order, "ABORTED", s.now())
		case saga.Failed:
			log.Printf("flares: pack order %s: saga FAILED (%s): operator needed", d.Order, in.LastError)
		}
	}}
}
