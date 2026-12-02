package voice

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/media/internal/domain/voice"
	"github.com/devcldkai229/glitch/services/media/internal/ports"
)

// CaptureTTL bounds an AI capture token; the worker asks again before it
// expires, so a revoked session stops at the latest after this long.
const CaptureTTL = 10 * time.Minute

// IsAI reports an AI capture identity ("ai:<purpose>:<session>").
func IsAI(identity string) bool {
	_, _, err := voice.ParseAIIdentity(identity)
	return err == nil
}

// CaptureGrant is what an AI capture worker needs to listen to one voice room.
type CaptureGrant struct {
	URL, Token, Room, Identity string
	Participants               []ports.Participant
}

// Roster is the current admissions of one voice channel (empty when no room
// is open). Internal callers only: the caller already decided the actor may
// see the channel.
func (s *Service) Roster(ctx context.Context, channelID uuid.UUID) ([]ports.Participant, error) {
	if channelID == uuid.Nil {
		return nil, ErrInvalidInput
	}
	rs, err := s.Store.Rosters(ctx, []uuid.UUID{channelID})
	if err != nil {
		return nil, ErrUnavailable
	}
	return rs[channelID], nil
}

// AICapture mints a hidden, subscribe-only, no-publish token for an AI
// capture worker in the channel's open room (GL-ADR-062). Whether capture is
// allowed (consent, purpose) is the calling AI service's decision; Media only
// guarantees the token cannot publish, cannot be seen in the room and expires.
// ErrNotFound when the channel has no open room.
func (s *Service) AICapture(ctx context.Context, channelID, speechSessionID uuid.UUID, purpose string) (CaptureGrant, error) {
	if speechSessionID == uuid.Nil || purpose != voice.AIPurposeInterpreter {
		return CaptureGrant{}, ErrInvalidInput
	}
	ps, err := s.Roster(ctx, channelID)
	if err != nil {
		return CaptureGrant{}, err
	}
	if len(ps) == 0 || ps[0].RoomName == "" {
		return CaptureGrant{}, ErrNotFound
	}
	identity := voice.AIIdentity(purpose, speechSessionID)
	token, err := s.Tokens.Viewer(ps[0].RoomName, identity, CaptureTTL)
	if err != nil {
		return CaptureGrant{}, err
	}
	return CaptureGrant{URL: s.InternalURL, Token: token, Room: ps[0].RoomName, Identity: identity, Participants: ps}, nil
}
