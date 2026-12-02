package internalapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

var _ ports.Packs = (*Cosmetics)(nil)

// Offer implements ports.Packs (GL-ADR-057): the pack's Coin price and how
// many of its items the user owns.
func (c *Cosmetics) Offer(ctx context.Context, slug string, user uuid.UUID) (ports.PackOffer, error) {
	var out struct {
		Slug       string `json:"slug"`
		Status     string `json:"status"`
		PriceCoins int64  `json:"price_coins"`
		Items      int    `json:"items"`
		Owned      int    `json:"owned"`
	}
	if err := c.c.get(ctx, "/internal/v1/packs/"+url.PathEscape(slug)+"/offer?user_id="+user.String(), &out); err != nil {
		return ports.PackOffer{}, err
	}
	return ports.PackOffer{Slug: out.Slug, Status: out.Status, PriceCoins: out.PriceCoins, Items: out.Items, Owned: out.Owned}, nil
}

// Grant implements ports.Packs: idempotent per order on the Cosmetics side.
// 409 NOT_FOR_SALE is ports.ErrNotForSale (a refusal, not an outage).
// Revoke implements ports.Packs (POST /internal/v1/orders/{id}/revoke).
func (c *Cosmetics) Revoke(ctx context.Context, user, order uuid.UUID, reason string) error {
	if c.c.base == "" || c.c.key == "" {
		return ports.ErrUnavailable
	}
	body, _ := json.Marshal(map[string]any{"user_id": user, "reason": reason})
	err := c.c.breaker.Do(ctx, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.c.base+"/internal/v1/orders/"+order.String()+"/revoke", bytes.NewReader(body))
		if err != nil {
			return obs.Benign(fmt.Errorf("%w: %v", ports.ErrUnavailable, err))
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Glitch-Internal-Key", c.c.key)
		resp, err := c.c.http.Do(req)
		if err != nil {
			return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		if resp.StatusCode/100 != 2 {
			return fmt.Errorf("%w: status %d", ports.ErrUnavailable, resp.StatusCode)
		}
		return nil
	})
	if errors.Is(err, obs.ErrOpen) {
		return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	return err
}

func (c *Cosmetics) Grant(ctx context.Context, slug string, user, order uuid.UUID) error {
	if c.c.base == "" || c.c.key == "" {
		return ports.ErrUnavailable
	}
	body, _ := json.Marshal(map[string]any{"user_id": user, "order_id": order})
	err := c.c.breaker.Do(ctx, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.c.base+"/internal/v1/packs/"+url.PathEscape(slug)+"/grants", bytes.NewReader(body))
		if err != nil {
			return obs.Benign(fmt.Errorf("%w: %v", ports.ErrUnavailable, err))
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Glitch-Internal-Key", c.c.key)
		resp, err := c.c.http.Do(req)
		if err != nil {
			return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return obs.Benign(ports.ErrNotFound)
		case resp.StatusCode == http.StatusConflict:
			return obs.Benign(ports.ErrNotForSale)
		case resp.StatusCode/100 != 2:
			return fmt.Errorf("%w: status %d", ports.ErrUnavailable, resp.StatusCode)
		}
		return nil
	})
	if errors.Is(err, obs.ErrOpen) {
		return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	return err
}
