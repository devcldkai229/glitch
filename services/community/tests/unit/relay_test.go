package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/snspub"
	"github.com/devcldkai229/glitch/services/community/internal/relay"
)

func TestCommunityRelayRouting(t *testing.T) {
	t.Parallel()
	if ch, ok := relay.RedisChannelFor(relay.Target{EventType: "channel.updated", CommunityID: "c1", ChannelID: "x"}); !ok || ch != "rt:comm:c1" {
		t.Fatalf("community events go to rt:comm: %q %v", ch, ok)
	}
	if _, ok := relay.RedisChannelFor(relay.Target{EventType: "member.kicked"}); ok {
		t.Fatal("an event without community_id is parked")
	}
	for ev, want := range map[string]bool{"member.kicked": true, "community.ownership_transferred": true, "channel.updated": false} {
		if snspub.Durable(ev) != want {
			t.Fatalf("Durable(%s)=%v", ev, !want)
		}
	}
	if err := snspub.ValidateLocalEndpoint("https://sns.us-east-1.amazonaws.com"); err == nil {
		t.Fatal("real AWS endpoint must be refused")
	}
}
