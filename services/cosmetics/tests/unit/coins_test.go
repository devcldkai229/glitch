package unit_test

import (
	"testing"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
)

// TestPackCoinPrice (GL-ADR-057): VND lists divide by 380 đ per Coin, USD
// lists convert at 25,000 đ; always rounded up; free packs cost nothing.
func TestPackCoinPrice(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		price *domain.Price
		want  int64
	}{
		{nil, 0},
		{&domain.Price{AmountMinor: 0, Currency: "VND"}, 0},
		{&domain.Price{AmountMinor: 380, Currency: "VND"}, 1},
		{&domain.Price{AmountMinor: 381, Currency: "VND"}, 2},
		{&domain.Price{AmountMinor: 49000, Currency: "VND"}, 129},
		{&domain.Price{AmountMinor: 499, Currency: "USD"}, 329},
		{&domain.Price{AmountMinor: 1, Currency: "USD"}, 1},
	} {
		if got := c.price.Coins(); got != c.want {
			t.Errorf("%+v: %d Coins, want %d", c.price, got, c.want)
		}
	}
}
