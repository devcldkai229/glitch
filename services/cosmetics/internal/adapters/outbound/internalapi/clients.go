// Package internalapi calls the Community and Messaging internal APIs with
// X-Glitch-Internal-Key and short timeouts. Failures are ErrUnavailable;
// callers fail closed (no effect is played).
package internalapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// ErrUnavailable: the peer could not answer.
var ErrUnavailable = errors.New("internalapi: unavailable")

type caller struct {
	base string
	key  string
	http *http.Client
}

func (c caller) do(ctx context.Context, method, path string, body, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.base, "/")+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.http
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return res.StatusCode, nil
	}
	if res.StatusCode/100 != 2 {
		return res.StatusCode, fmt.Errorf("%w: status %d", ErrUnavailable, res.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out); err != nil {
			return res.StatusCode, fmt.Errorf("%w: decode: %v", ErrUnavailable, err)
		}
	}
	return res.StatusCode, nil
}

// Community implements ports.Community.
type Community struct{ c caller }

// NewCommunity builds the Community client.
func NewCommunity(baseURL, key string) *Community {
	return &Community{c: caller{base: baseURL, key: key, http: obs.BreakerClient(4*time.Second, obs.NewBreaker("cosmetics", "community"))}}
}

// IsMember asks Community #community-check with no extra permission: allowed = active member.
func (k *Community) IsMember(ctx context.Context, userID, communityID uuid.UUID) (bool, error) {
	var out struct {
		Allowed bool `json:"allowed"`
	}
	code, err := k.c.do(ctx, http.MethodPost, "/internal/v1/authz/community-check",
		map[string]any{"user_id": userID.String(), "community_id": communityID.String(), "need": []string{}}, &out)
	if err != nil {
		return false, err
	}
	return code == http.StatusOK && out.Allowed, nil
}

// Channel reads a community channel; DMs and unknown ids are ErrNotFound.
func (k *Community) Channel(ctx context.Context, channelID uuid.UUID) (ports.ChannelInfo, error) {
	var out struct {
		CommunityID string `json:"community_id"`
		ChannelType string `json:"channel_type"`
		State       string `json:"state"`
	}
	code, err := k.c.do(ctx, http.MethodGet, "/internal/v1/channels/"+channelID.String(), nil, &out)
	if err != nil {
		return ports.ChannelInfo{}, err
	}
	if code == http.StatusNotFound {
		return ports.ChannelInfo{}, ports.ErrNotFound
	}
	cid, err := uuid.Parse(out.CommunityID)
	if err != nil {
		return ports.ChannelInfo{}, ports.ErrNotFound
	}
	return ports.ChannelInfo{CommunityID: cid, Type: out.ChannelType, State: out.State}, nil
}

// Messaging implements ports.Messages.
type Messaging struct{ c caller }

// NewMessaging builds the Messaging client.
func NewMessaging(baseURL, key string) *Messaging {
	return &Messaging{c: caller{base: baseURL, key: key, http: obs.BreakerClient(4*time.Second, obs.NewBreaker("cosmetics", "messaging"))}}
}

// Get reads one committed message through #27 batch-get.
func (m *Messaging) Get(ctx context.Context, id uuid.UUID) (ports.MessageInfo, error) {
	var out struct {
		Items []struct {
			ID        string  `json:"id"`
			ChannelID string  `json:"channel_id"`
			AuthorID  *string `json:"author_id"`
			CreatedAt string  `json:"created_at"`
			Deleted   bool    `json:"deleted"`
		} `json:"items"`
	}
	if _, err := m.c.do(ctx, http.MethodPost, "/internal/v1/messages/batch-get", map[string]any{"ids": []string{id.String()}}, &out); err != nil {
		return ports.MessageInfo{}, err
	}
	for _, it := range out.Items {
		if it.ID != id.String() || it.AuthorID == nil {
			continue
		}
		ch, err1 := uuid.Parse(it.ChannelID)
		author, err2 := uuid.Parse(*it.AuthorID)
		at, err3 := time.Parse(time.RFC3339Nano, it.CreatedAt)
		if err1 != nil || err2 != nil || err3 != nil {
			return ports.MessageInfo{}, ports.ErrNotFound
		}
		return ports.MessageInfo{ID: id, ChannelID: ch, AuthorID: author, CreatedAt: at, Deleted: it.Deleted}, nil
	}
	return ports.MessageInfo{}, ports.ErrNotFound
}

// Media implements ports.Voice (GET /internal/v1/voice/users/{id}).
type Media struct{ c caller }

// NewMedia builds the Media client.
func NewMedia(baseURL, key string) *Media {
	return &Media{c: caller{base: baseURL, key: key, http: obs.BreakerClient(4*time.Second, obs.NewBreaker("cosmetics", "media"))}}
}

// Active returns the user's current voice admission.
func (m *Media) Active(ctx context.Context, userID uuid.UUID) (ports.VoiceState, error) {
	var out struct {
		Connected bool   `json:"connected"`
		ChannelID string `json:"channel_id"`
		State     string `json:"state"`
	}
	if _, err := m.c.do(ctx, http.MethodGet, "/internal/v1/voice/users/"+userID.String(), nil, &out); err != nil {
		return ports.VoiceState{}, err
	}
	st := ports.VoiceState{Connected: out.Connected, State: out.State}
	if out.Connected {
		id, err := uuid.Parse(out.ChannelID)
		if err != nil {
			return ports.VoiceState{}, fmt.Errorf("%w: bad channel id", ErrUnavailable)
		}
		st.ChannelID = id
	}
	return st, nil
}
