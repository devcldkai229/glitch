package voice

import (
	"context"
	"errors"
	"log"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/media/internal/domain/voice"
	"github.com/devcldkai229/glitch/services/media/internal/ports"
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
			log.Printf("media: remove replaced participant: %v", err)
		}
		s.Publisher.Publish(ctx, event(old))
	}
	if res.NewSession {
		if err := s.Rooms.EnsureRoom(ctx, res.Session.RoomName, voice.MaxStageSize); err != nil {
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
			log.Printf("media: close stage remove: %v", err)
		}
		if ended != nil {
			s.Publisher.Publish(ctx, event(*ended))
		}
	}
	if room != "" {
		if err := s.Rooms.DeleteRoom(ctx, room); err != nil {
			log.Printf("media: close stage room: %v", err)
		}
	}
	return nil
}
