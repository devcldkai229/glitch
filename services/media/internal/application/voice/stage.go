package voice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/media/internal/domain/voice"
	"github.com/devcldkai229/glitch/services/media/internal/ports"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// StageResult is what a host or cohost needs to join a Live stage.
type StageResult struct {
	Participant ports.Participant
	Session     ports.Session
	Token       string
	URL         string
}

// JoinStage seats userID on a broadcast's stage (GL-ADR-040). Broadcast
// Control already decided the user is the host or an accepted cohost; this
// reuses the lease / fence admission (one interactive connection per user)
// and the seat cap of MaxStageSize. Called only over the internal API.
func (s *Service) JoinStage(ctx context.Context, userID, broadcastID, idem uuid.UUID, displayName string) (StageResult, error) {
	if userID == uuid.Nil || broadcastID == uuid.Nil || idem == uuid.Nil {
		return StageResult{}, ErrInvalidInput
	}
	res, err := s.Store.Join(ctx, ports.JoinInput{
		ContextType: voice.ContextBroadcastStage, UserID: userID, ChannelID: broadcastID,
		UserLimit: voice.MaxStageSize, CanSpeak: true, IdempotencyKey: idem, Now: s.now(),
	})
	switch {
	case errors.Is(err, ports.ErrRoomFull):
		return StageResult{}, ErrRoomFull
	case errors.Is(err, ports.ErrStaleIdempotency):
		return StageResult{}, ErrStaleKey
	case err != nil:
		return StageResult{}, err
	}
	if res.Replaced != nil {
		old := *res.Replaced
		if err := s.Rooms.RemoveParticipant(ctx, old.RoomName, old.Identity); err != nil {
			obs.Logf(ctx, "media: remove replaced participant: %v", err)
		}
		s.Publisher.Publish(ctx, event(old))
	}
	if res.NewSession {
		if err := s.Rooms.EnsureRoom(ctx, res.Session.RoomName, voice.StageRoomSize); err != nil {
			_, _ = s.Store.EndByIdentity(ctx, res.Session.RoomName, res.Participant.Identity, voice.StateExpired, "SFU_UNAVAILABLE", s.now())
			return StageResult{}, ErrUnavailable
		}
	}
	token, err := s.Tokens.Stage(res.Session.RoomName, res.Participant.Identity, displayName, TokenTTL)
	if err != nil {
		return StageResult{}, err
	}
	return StageResult{Participant: res.Participant, Session: res.Session, Token: token, URL: s.PublicURL}, nil
}

// StageRoom returns the SFU room of a broadcast's open stage ("" when none).
func (s *Service) StageRoom(ctx context.Context, broadcastID uuid.UUID) (string, int, error) {
	ps, err := s.Store.StageParticipants(ctx, broadcastID)
	if err != nil || len(ps) == 0 {
		return "", 0, err
	}
	return ps[0].RoomName, len(ps), nil
}

// CloseStage ends every seat of a broadcast's stage and drops the SFU room
// (the broadcast ended). Idempotent; the reconciler closes the empty session.
func (s *Service) CloseStage(ctx context.Context, broadcastID uuid.UUID) error {
	ps, err := s.Store.StageParticipants(ctx, broadcastID)
	if err != nil {
		return err
	}
	room := ""
	for _, p := range ps {
		room = p.RoomName
		ended, err := s.Store.EndByIdentity(ctx, p.RoomName, p.Identity, voice.StateRevoked, "BROADCAST_ENDED", s.now())
		if err != nil {
			return err
		}
		if err := s.Rooms.RemoveParticipant(ctx, p.RoomName, p.Identity); err != nil {
			obs.Logf(ctx, "media: close stage remove: %v", err)
		}
		if ended != nil {
			s.Publisher.Publish(ctx, event(*ended))
		}
	}
	if room != "" {
		if err := s.Rooms.DeleteRoom(ctx, room); err != nil {
			obs.Logf(ctx, "media: close stage room: %v", err)
		}
	}
	return nil
}

// ViewerTTL bounds a viewer join token (LiveKit refreshes it while connected).
const ViewerTTL = 2 * time.Minute

// WatchResult is a low-latency viewer admission.
type WatchResult struct {
	URL, Token, Room string
}

// WatchStage admits a viewer to a broadcast's open stage room over WebRTC
// (subscribe only, hidden). Broadcast Control already decided the user may
// watch and that the low-latency path has room; ErrNotFound when no stage is
// open (the broadcast is not live): the viewer stays on LL-HLS.
func (s *Service) WatchStage(ctx context.Context, broadcastID, userID uuid.UUID) (WatchResult, error) {
	if broadcastID == uuid.Nil || userID == uuid.Nil {
		return WatchResult{}, ErrInvalidInput
	}
	room, _, err := s.StageRoom(ctx, broadcastID)
	if err != nil {
		return WatchResult{}, err
	}
	if room == "" {
		return WatchResult{}, ErrNotFound
	}
	nonce := make([]byte, 6)
	_, _ = rand.Read(nonce)
	token, err := s.Tokens.Viewer(room, voice.ViewerIdentity(broadcastID, userID, hex.EncodeToString(nonce)), ViewerTTL)
	if err != nil {
		return WatchResult{}, err
	}
	return WatchResult{URL: s.PublicURL, Token: token, Room: room}, nil
}

// KickViewer drops every WebRTC connection a viewer has in a broadcast's stage
// room and refuses the viewer tokens it still holds (they live ViewerTTL).
func (s *Service) KickViewer(ctx context.Context, broadcastID, userID uuid.UUID) error {
	if broadcastID == uuid.Nil || userID == uuid.Nil {
		return ErrInvalidInput
	}
	s.kicked.add(broadcastID, userID, time.Now().Add(ViewerTTL+time.Minute))
	room, _, err := s.StageRoom(ctx, broadcastID)
	if err != nil || room == "" {
		return err
	}
	ids, err := s.Rooms.ListIdentities(ctx, room)
	if err != nil {
		return err
	}
	for identity := range ids {
		b, u, err := voice.ParseViewerIdentity(identity)
		if err != nil || b != broadcastID || u != userID {
			continue
		}
		if err := s.Rooms.RemoveParticipant(ctx, room, identity); err != nil {
			return err
		}
	}
	return nil
}

// kickList remembers removed viewers until their tokens expire (per instance;
// the token TTL bounds what another instance could still admit).
type kickList struct {
	mu sync.Mutex
	m  map[[2]uuid.UUID]time.Time
}

func (k *kickList) add(b, u uuid.UUID, until time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.m == nil {
		k.m = map[[2]uuid.UUID]time.Time{}
	}
	now := time.Now()
	for key, t := range k.m {
		if now.After(t) {
			delete(k.m, key)
		}
	}
	k.m[[2]uuid.UUID{b, u}] = until
}

func (k *kickList) has(b, u uuid.UUID, now time.Time) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	t, ok := k.m[[2]uuid.UUID{b, u}]
	return ok && now.Before(t)
}

// IsViewer reports a low-latency Live viewer identity (never a session row).
func IsViewer(identity string) bool {
	_, _, err := voice.ParseViewerIdentity(identity)
	return err == nil
}
