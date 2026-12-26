package voice

import (
	"context"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/media/internal/domain/voice"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// WebhookEvent is the part of a verified LiveKit webhook this service uses.
type WebhookEvent struct {
	ID       string
	Event    string // participant_joined | participant_left | room_finished | ...
	Room     string
	Identity string
	SID      string
	// Track events: the slot source ("CAMERA"/"SCREEN", "" for audio) and when
	// LiveKit emitted the event.
	TrackSource string
	CreatedAt   time.Time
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
	if IsViewer(ev.Identity) {
		return nil // low-latency Live viewers hold no session row (admitted at the edge)
	}
	if IsAI(ev.Identity) {
		return nil // AI capture participant (GL-ADR-062): hidden, subscribe only, no seat
	}
	switch ev.Event {
	case "participant_joined":
		if IsRecorder(ev.Identity) {
			return nil // LiveKit Egress compositing a Live stage (GL-ADR-040), joined server-side
		}
		p, err := s.Store.MarkConnected(ctx, ev.Room, ev.Identity, ev.SID, now)
		if err != nil {
			return err
		}
		if p == nil {
			// Not (or no longer) admitted: never let it stay in the room.
			if err := s.Rooms.RemoveParticipant(ctx, ev.Room, ev.Identity); err != nil {
				obs.Logf(ctx, "media: remove unadmitted participant: %v", err)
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
	case "track_published":
		if ev.TrackSource == "" {
			return nil
		}
		p, err := s.Store.ParticipantByIdentity(ctx, ev.Room, ev.Identity)
		if err != nil || p == nil {
			return err
		}
		if p.ContextType == voice.ContextBroadcastStage {
			return nil // stage tokens carry camera / screen; there are no voice slots to enforce
		}
		has := (ev.TrackSource == voice.SourceCamera && p.Camera) || (ev.TrackSource == voice.SourceScreen && p.Screen)
		if !has {
			// Published without a slot (a stale grant): re-apply the real grants.
			if err := s.Rooms.SetPermission(ctx, ev.Room, ev.Identity, grantsOf(*p)); err != nil {
				obs.Logf(ctx, "media: re-apply grants: %v", err)
			}
		}
	case "track_unpublished":
		if ev.TrackSource == "" {
			return nil
		}
		before := ev.CreatedAt
		if before.IsZero() {
			before = now
		}
		// The browser stopped the source (OS "Stop sharing", closed tab):
		// free the slot so someone else can share.
		p, err := s.Store.ReleaseByIdentity(ctx, ev.Room, ev.Identity, ev.TrackSource, before)
		if err != nil || p == nil {
			return err
		}
		s.revokeVideo(ctx, *p)
	}
	return nil
}

// IsRecorder reports LiveKit Egress's own participant (identity = egress id,
// "EG_…"). It joins with a token LiveKit mints for itself, straight on the
// SFU, never through the RTC edge; user identities are always "u:<id>:f:<n>"
// (voice.Identity), so the two cannot collide.
func IsRecorder(identity string) bool {
	if _, _, err := voice.ParseIdentity(identity); err == nil {
		return false
	}
	return strings.HasPrefix(identity, "EG_")
}

// Reconciler timings (design Rev3 §5.3 / §13).
const (
	ConnectGrace   = 30 * time.Second // CONNECTING without the SFU confirming
	SlotGrace      = 30 * time.Second // publish slot without a published track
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
		obs.Logf(ctx, "media: reconcile stale: %v", err)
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
		obs.Logf(ctx, "media: reconcile sample: %v", err)
	}
	for _, p := range connected {
		if p.ContextType == voice.ContextBroadcastStage {
			continue // the stage's id is a broadcast, not a channel: Broadcast Control decides and closes it
		}
		d, err := s.Authz.Check(ctx, p.UserID, p.ChannelID, []string{PermView, PermConnect})
		if err != nil || d.Allowed {
			continue // Community down: keep healthy calls (fail closed applies to new joins)
		}
		if e, err := s.Store.EndByIdentity(ctx, p.RoomName, p.Identity, voice.StateRevoked, "PERMISSION_REVOKED", now); err == nil && e != nil {
			if err := s.Rooms.RemoveParticipant(ctx, e.RoomName, e.Identity); err != nil {
				obs.Logf(ctx, "media: remove revoked: %v", err)
			}
			s.Publisher.Publish(ctx, event(*e))
		}
	}

	// 4. Video slots whose track never appeared or is gone (client crashed
	// between reserve and publish, missed webhook) → give them back.
	slots, err := s.Store.OldSlots(ctx, now.Add(-SlotGrace), reconcileBatch)
	if err != nil {
		obs.Logf(ctx, "media: reconcile slots: %v", err)
	}
	video := map[string]map[string]map[string]bool{}
	for _, sl := range slots {
		room := sl.Participant.RoomName
		byID, ok := video[room]
		if !ok {
			if byID, err = s.Rooms.ListVideo(ctx, room); err != nil {
				continue // SFU down: decide next pass
			}
			video[room] = byID
		}
		if byID[sl.Participant.Identity][sl.Source] {
			continue
		}
		if p, err := s.Store.ReleaseByIdentity(ctx, room, sl.Participant.Identity, sl.Source, now); err == nil && p != nil {
			s.revokeVideo(ctx, *p)
		}
	}

	closed, err := s.Store.CloseEmpty(ctx, now.Add(-EmptyGrace), reconcileBatch, now)
	if err != nil {
		obs.Logf(ctx, "media: reconcile close: %v", err)
	}
	for _, sess := range closed {
		if err := s.Rooms.DeleteRoom(ctx, sess.RoomName); err != nil {
			obs.Logf(ctx, "media: delete room: %v", err)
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
