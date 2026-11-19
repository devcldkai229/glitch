package ws

import (
	"context"
	"log"
	"time"

	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"
)

// Revalidator re-authorizes a client's subscriptions after a permission
// change seen on its community stream (kick, ban, leave, role or channel
// override change). Subscriptions are only checked at sub time otherwise, so
// without this a kicked member would keep receiving a private channel.
type Revalidator struct {
	Hub     *hub.Hub
	Authz   ports.Authorizer
	Timeout time.Duration
}

// Handle is a hub.PermissionHook. Any authz failure closes the socket (fail
// closed): the client reconnects and every subscription is checked again.
func (r *Revalidator) Handle(c *hub.Client, communityID uuid.UUID, meta protocol.EventMeta) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = authzTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	r.Authz.Invalidate(c.UserID)

	var revokedComms []uuid.UUID
	if hub.Removal(meta.Type) && (meta.UserID == c.UserID || meta.UserID == uuid.Nil) {
		member, err := r.Authz.CommunityMember(ctx, c.UserID, communityID)
		if err != nil {
			r.failClosed(c, err)
			return
		}
		if !member {
			revokedComms = []uuid.UUID{communityID}
		}
	}

	var revokedChannels []uuid.UUID
	channels := c.SubscribedChannels()
	for start := 0; start < len(channels); start += 100 {
		batch := channels[start:min(start+100, len(channels))]
		allowed, err := r.Authz.CheckBatch(ctx, c.UserID, batch)
		if err != nil {
			r.failClosed(c, err)
			return
		}
		for _, id := range batch {
			if !allowed[id] {
				revokedChannels = append(revokedChannels, id)
			}
		}
	}
	if len(revokedChannels) == 0 && len(revokedComms) == 0 {
		return
	}
	if err := r.Hub.Unsubscribe(ctx, c, revokedChannels); err != nil {
		r.failClosed(c, err)
		return
	}
	if err := r.Hub.UnsubscribeCommunities(ctx, c, revokedComms); err != nil {
		r.failClosed(c, err)
		return
	}
	c.Enqueue(protocol.Revoked(revokedChannels, revokedComms))
}

func (r *Revalidator) failClosed(c *hub.Client, err error) {
	log.Printf("realtime: revalidate %s: %v (closing)", c.ID, err)
	c.Kill(1011, "authorization unavailable")
}
