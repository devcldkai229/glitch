// Package livekit adapts the self-hosted LiveKit SFU (GL-ADR-032): room
// administration over its private RoomService API, participant token signing
// and verification (used by the RTC edge check), and webhook verification.
package livekit

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/media/internal/domain/voice"
	"github.com/devcldkai229/glitch/services/media/internal/ports"
	"github.com/livekit/protocol/auth"
	lkproto "github.com/livekit/protocol/livekit"
	"github.com/livekit/protocol/webhook"
	lksdk "github.com/livekit/server-sdk-go/v2"
)

// Client implements ports.Rooms and ports.Tokens.
type Client struct {
	key, secret string
	rooms       *lksdk.RoomServiceClient
}

// New builds a client for the private API URL (http://host:7880).
func New(apiURL, key, secret string) (*Client, error) {
	if apiURL == "" || key == "" || len(secret) < 32 {
		return nil, errors.New("livekit: LIVEKIT_API_URL, LIVEKIT_API_KEY and a >=32 char LIVEKIT_API_SECRET are required")
	}
	return &Client{key: key, secret: secret, rooms: lksdk.NewRoomServiceClient(apiURL, key, secret)}, nil
}

// EnsureRoom creates the room (idempotent at LiveKit: an existing room is returned).
func (c *Client) EnsureRoom(ctx context.Context, room string, maxParticipants int) error {
	_, err := c.rooms.CreateRoom(ctx, &lkproto.CreateRoomRequest{
		Name: room, EmptyTimeout: 300, DepartureTimeout: 20, MaxParticipants: uint32(maxParticipants),
	})
	return err
}

// RemoveParticipant disconnects one identity; "not found" is success.
func (c *Client) RemoveParticipant(ctx context.Context, room, identity string) error {
	_, err := c.rooms.RemoveParticipant(ctx, &lkproto.RoomParticipantIdentity{Room: room, Identity: identity})
	if isNotFound(err) {
		return nil
	}
	return err
}

// SetPermission applies the full grant set. Sources not granted any more
// are stopped by LiveKit (unpublished); a live microphone losing Speak is
// also muted explicitly (server mute must take effect at once).
func (c *Client) SetPermission(ctx context.Context, room, identity string, g ports.Grants) error {
	perm := &lkproto.ParticipantPermission{CanSubscribe: g.Hear, CanPublishData: false}
	if g.Speak {
		perm.CanPublishSources = append(perm.CanPublishSources, lkproto.TrackSource_MICROPHONE)
	}
	if g.Camera {
		perm.CanPublishSources = append(perm.CanPublishSources, lkproto.TrackSource_CAMERA)
	}
	if g.Screen {
		perm.CanPublishSources = append(perm.CanPublishSources,
			lkproto.TrackSource_SCREEN_SHARE, lkproto.TrackSource_SCREEN_SHARE_AUDIO)
	}
	perm.CanPublish = len(perm.CanPublishSources) > 0
	info, err := c.rooms.UpdateParticipant(ctx, &lkproto.UpdateParticipantRequest{Room: room, Identity: identity, Permission: perm})
	if isNotFound(err) {
		return nil
	}
	if err != nil || info == nil {
		return err
	}
	for _, t := range info.Tracks {
		if t.Muted {
			continue
		}
		stop := (t.Source == lkproto.TrackSource_MICROPHONE && !g.Speak) ||
			(t.Source == lkproto.TrackSource_CAMERA && !g.Camera) ||
			((t.Source == lkproto.TrackSource_SCREEN_SHARE || t.Source == lkproto.TrackSource_SCREEN_SHARE_AUDIO) && !g.Screen)
		if !stop {
			continue
		}
		if _, err := c.rooms.MutePublishedTrack(ctx, &lkproto.MuteRoomTrackRequest{
			Room: room, Identity: identity, TrackSid: t.Sid, Muted: true,
		}); err != nil && !isNotFound(err) {
			return err
		}
	}
	return nil
}

// ListVideo is identity → published video sources of a room ("CAMERA", "SCREEN").
func (c *Client) ListVideo(ctx context.Context, room string) (map[string]map[string]bool, error) {
	res, err := c.rooms.ListParticipants(ctx, &lkproto.ListParticipantsRequest{Room: room})
	if isNotFound(err) {
		return map[string]map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]bool, len(res.Participants))
	for _, p := range res.Participants {
		set := map[string]bool{}
		for _, t := range p.Tracks {
			if src := VideoSource(t.Source); src != "" {
				set[src] = true
			}
		}
		out[p.Identity] = set
	}
	return out, nil
}

// VideoSource maps a LiveKit track source to a publish slot source ("" for
// the microphone and screen-share audio, which ride on the screen slot).
func VideoSource(s lkproto.TrackSource) string {
	switch s {
	case lkproto.TrackSource_CAMERA:
		return voice.SourceCamera
	case lkproto.TrackSource_SCREEN_SHARE:
		return voice.SourceScreen
	}
	return ""
}

// DeleteRoom ends a room; "not found" is success.
func (c *Client) DeleteRoom(ctx context.Context, room string) error {
	_, err := c.rooms.DeleteRoom(ctx, &lkproto.DeleteRoomRequest{Room: room})
	if isNotFound(err) {
		return nil
	}
	return err
}

// ListIdentities is identity → participant SID of a room.
func (c *Client) ListIdentities(ctx context.Context, room string) (map[string]string, error) {
	res, err := c.rooms.ListParticipants(ctx, &lkproto.ListParticipantsRequest{Room: room})
	if isNotFound(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(res.Participants))
	for _, p := range res.Participants {
		out[p.Identity] = p.Sid
	}
	return out, nil
}

// Participant signs a room-scoped join token: microphone only, no data
// channel, no admin. Short-lived; LiveKit refreshes it for a connected client
// with the same identity (the edge check re-binds identity → fence).
func (c *Client) Participant(room, identity, name string, canSpeak bool, ttl time.Duration) (string, error) {
	f, t := false, true
	grant := &auth.VideoGrant{RoomJoin: true, Room: room, CanSubscribe: &t, CanPublishData: &f, CanUpdateOwnMetadata: &f}
	if canSpeak {
		grant.CanPublish = &t
		grant.CanPublishSources = []string{"microphone"}
	} else {
		grant.CanPublish = &f
	}
	return auth.NewAccessToken(c.key, c.secret).SetIdentity(identity).SetName(name).
		SetVideoGrant(grant).SetValidFor(ttl).ToJWT()
}

// Stage mints a Live stage token (GL-ADR-040): the host or a cohost may
// publish microphone, camera and screen share; data stays off.
func (c *Client) Stage(room, identity, name string, ttl time.Duration) (string, error) {
	f, t := false, true
	grant := &auth.VideoGrant{RoomJoin: true, Room: room, CanSubscribe: &t, CanPublish: &t, CanPublishData: &f,
		CanUpdateOwnMetadata: &f, CanPublishSources: []string{"microphone", "camera", "screen_share", "screen_share_audio"}}
	return auth.NewAccessToken(c.key, c.secret).SetIdentity(identity).SetName(name).
		SetVideoGrant(grant).SetValidFor(ttl).ToJWT()
}

// Viewer mints a low-latency Live viewer token: hidden (not in the room's
// participant list, never seen by the stage), subscribe only.
func (c *Client) Viewer(room, identity string, ttl time.Duration) (string, error) {
	f, t := false, true
	grant := &auth.VideoGrant{RoomJoin: true, Room: room, CanSubscribe: &t, CanPublish: &f, CanPublishData: &f,
		CanUpdateOwnMetadata: &f, Hidden: true}
	return auth.NewAccessToken(c.key, c.secret).SetIdentity(identity).SetVideoGrant(grant).SetValidFor(ttl).ToJWT()
}

// Verify checks a participant token (signature with our secret, expiry) and
// returns its identity and room.
func (c *Client) Verify(token string) (string, string, error) {
	v, err := auth.ParseAPIToken(token)
	if err != nil {
		return "", "", err
	}
	if v.APIKey() != c.key {
		return "", "", errors.New("livekit: unknown api key")
	}
	_, grants, err := v.Verify(c.secret)
	if err != nil {
		return "", "", err
	}
	if grants.Video == nil || !grants.Video.RoomJoin || grants.Video.Room == "" || grants.Video.RoomAdmin {
		return "", "", errors.New("livekit: not a participant token")
	}
	return v.Identity(), grants.Video.Room, nil
}

// ReceiveWebhook verifies the signed body (Authorization: JWT with the body hash).
func (c *Client) ReceiveWebhook(r *http.Request) (*lkproto.WebhookEvent, error) {
	return webhook.ReceiveWebhookEvent(r, auth.NewSimpleKeyProvider(c.key, c.secret))
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	var te interface{ Code() string }
	if errors.As(err, &te) && slices.Contains([]string{"not_found"}, te.Code()) {
		return true
	}
	// The SDK may wrap the twirp error ("twirp error not_found: …").
	return strings.Contains(err.Error(), "twirp error not_found")
}

// Describe hides secrets in logs.
func (c *Client) String() string { return fmt.Sprintf("livekit{key=%s}", c.key) }
