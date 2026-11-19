package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/snspub"
	"github.com/devcldkai229/glitch/services/subscription/internal/relay"
)

func TestRelayRoutesBySubscriber(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		target relay.Target
		want   string
		ok     bool
	}{
		"community": {relay.Target{EventType: "entitlement.changed", CommunityID: "c1"}, "rt:comm:c1", true},
		"user":      {relay.Target{EventType: "subscription.changed", UserID: "u1"}, "rt:user:u1", true},
		"neither":   {relay.Target{EventType: "subscription.changed"}, "", false},
	} {
		got, ok := relay.RedisChannelFor(c.target)
		if got != c.want || ok != c.ok {
			t.Fatalf("%s: got %q %v", name, got, ok)
		}
	}
	if !snspub.Durable("entitlement.changed") || !snspub.Durable("subscription.changed") || snspub.Durable("message.created") {
		t.Fatal("SNS carries only subscription events from this service")
	}
}
