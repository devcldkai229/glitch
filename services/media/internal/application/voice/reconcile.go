package voice

import (
	"context"
	"log"
	"time"

	"github.com/devcldkai229/glitch/services/media/internal/domain/voice"
)

// WebhookEvent is the part of a verified LiveKit webhook this service uses.
type WebhookEvent struct {
	ID       string
	Event    string // participant_joined | participant_left | room_finished | ...
	Room     string
	Identity string
	SID      string
}

// HandleWebhook applies one verified LiveKit event. Events are at-least-once
// and unordered: the inbox drops duplicates and the state machine only moves
// forward (a late "joined" after a revoke changes nothing; the reconciler
// then removes the stale SFU participant).
func (s *Service) HandleWebhook(ctx context.Context, ev WebhookEvent) error {
	if ev.ID != "" {
		fresh, err := s.Store.RecordWebhook(ctx, ev.ID, ev.Event)
		if err != nil || !fresh {
			return err
		}
	}
	now := s.now()
	switch ev.Event {
	case "participant_joined":
		p, err := s.Store.MarkConnected(ctx, ev.Room, ev.Identity, ev.SID, now)
		if err != nil {
			return err
		}
		if p == nil {
			// Not (or no longer) admitted: never let it stay in the room.
			if err := s.Rooms.RemoveParticipant(ctx, ev.Room, ev.Identity); err != nil {
				log.Printf("media: remove unadmitted participant: %v", err)
			}
			return nil
		}
		s.Publisher.Publish(ctx, event(*p))
	case "participant_left":
		p, err := s.Store.EndByIdentity(ctx, ev.Room, ev.Identity, voice.StateLeft, "DISCONNECTED", now)
		if err != nil || p == nil {
			return err
		}
		s.Publisher.Publish(ctx, event(*p))
	}
	return nil
}

// Reconciler timings (design Rev3 §5.3 / §13).
const (
	ConnectGrace   = 30 * time.Second // CONNECTING without the SFU confirming
	EmptyGrace     = 60 * time.Second // empty room before it is closed
	reconcileBatch = 200
)

// Reconcile runs one bounded pass:
//  1. admissions that never connected → confirm against the SFU or expire;
//  2. connected users who lost CONNECT_VOICE (kick, ban, role change, channel
//     archived) → revoke and disconnect (bounded delay ≈ one period + authz TTL);
//  3. rooms empty past the grace period → close and delete at the SFU.
func (s *Service) Reconcile(ctx context.Context) {
	now := s.now()
	stale, err := s.Store.StaleConnecting(ctx, now.Add(-ConnectGrace), reconcileBatch)
	if err != nil {
		log.Printf("media: reconcile stale: %v", err)
	}
	byRoom := map[string]map[string]string{}
	for _, p := range stale {
		ids, ok := byRoom[p.RoomName]
		if !ok {
			if ids, err = s.Rooms.ListIdentities(ctx, p.RoomName); err != nil {
				continue // SFU down: retry next pass, never expire on an unknown answer
			}
			byRoom[p.RoomName] = ids
		}
		if sid, present := ids[p.Identity]; present {
			if c, err := s.Store.MarkConnected(ctx, p.RoomName, p.Identity, sid, now); err == nil && c != nil {
				s.Publisher.Publish(ctx, event(*c))
			}
			continue
		}
		if e, err := s.Store.EndByIdentity(ctx, p.RoomName, p.Identity, voice.StateExpired, "NEVER_CONNECTED", now); err == nil && e != nil {
			s.Publisher.Publish(ctx, event(*e))
		}
	}

	connected, err := s.Store.ConnectedSample(ctx, 2000)
	if err != nil {
		log.Printf("media: reconcile sample: %v", err)
	}
	for _, p := range connected {
		d, err := s.Authz.Check(ctx, p.UserID, p.ChannelID, []string{PermView, PermConnect})
		if err != nil || d.Allowed {
			continue // Community down: keep healthy calls (fail closed applies to new joins)
		}
		if e, err := s.Store.EndByIdentity(ctx, p.RoomName, p.Identity, voice.StateRevoked, "PERMISSION_REVOKED", now); err == nil && e != nil {
			if err := s.Rooms.RemoveParticipant(ctx, e.RoomName, e.Identity); err != nil {
				log.Printf("media: remove revoked: %v", err)
			}
			s.Publisher.Publish(ctx, event(*e))
		}
	}

	closed, err := s.Store.CloseEmpty(ctx, now.Add(-EmptyGrace), reconcileBatch, now)
	if err != nil {
		log.Printf("media: reconcile close: %v", err)
	}
	for _, sess := range closed {
		if err := s.Rooms.DeleteRoom(ctx, sess.RoomName); err != nil {
			log.Printf("media: delete room: %v", err)
		}
	}
}

// RunReconciler loops until ctx is done.
func (s *Service) RunReconciler(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			rctx, cancel := context.WithTimeout(ctx, every)
			s.Reconcile(rctx)
			cancel()
		}
	}
}
