package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
)

func TestSubscriptionStatusIncludesGrace(t *testing.T) {
	t.Parallel()
	if !subscription.StatusGrace.Valid() {
		t.Fatal("GRACE must be a valid subscription status")
	}
	if subscription.Status("UNKNOWN").Valid() {
		t.Fatal("UNKNOWN must be invalid")
	}
}
