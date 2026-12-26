package internalapi

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"
)

// Media implements ports.Stage over Media Control's internal stage API.
type Media struct{ c client }

// NewMedia builds the Media Control client.
func NewMedia(base, key string) *Media { return &Media{c: newClient(base, key, "media")} }

// Join seats user on the broadcast's stage (POST /internal/v1/stage/{id}/join).
func (m *Media) Join(ctx context.Context, broadcast, user uuid.UUID, displayName string, idem uuid.UUID) (ports.StageSeat, error) {
	var resp struct {
		Token    string `json:"token"`
		URL      string `json:"url"`
		Room     string `json:"room"`
		Identity string `json:"identity"`
	}
	status, err := m.c.do(ctx, http.MethodPost, "/internal/v1/stage/"+broadcast.String()+"/join",
		map[string]any{"user_id": user, "display_name": displayName, "idempotency_key": idem}, &resp)
	if err != nil {
		if status == http.StatusConflict {
			return ports.StageSeat{}, ports.ErrConflict // stage full
		}
		return ports.StageSeat{}, err
	}
	return ports.StageSeat{Token: resp.Token, URL: resp.URL, Room: resp.Room, Identity: resp.Identity}, nil
}

// Room asks GET /internal/v1/stage/{id}.
func (m *Media) Room(ctx context.Context, broadcast uuid.UUID) (string, int, error) {
	var resp struct {
		Room   string `json:"room"`
		Seated int    `json:"seated"`
	}
	if _, err := m.c.do(ctx, http.MethodGet, "/internal/v1/stage/"+broadcast.String(), nil, &resp); err != nil {
		return "", 0, err
	}
	return resp.Room, resp.Seated, nil
}

// Close asks POST /internal/v1/stage/{id}/close.
func (m *Media) Close(ctx context.Context, broadcast uuid.UUID) error {
	_, err := m.c.do(ctx, http.MethodPost, "/internal/v1/stage/"+broadcast.String()+"/close", nil, nil)
	return err
}

// Kick asks POST /internal/v1/stage/{id}/kick.
func (m *Media) Kick(ctx context.Context, broadcast, user uuid.UUID) error {
	_, err := m.c.do(ctx, http.MethodPost, "/internal/v1/stage/"+broadcast.String()+"/kick", map[string]any{"user_id": user}, nil)
	return err
}

// Watch asks POST /internal/v1/stage/{id}/watch.
func (m *Media) Watch(ctx context.Context, broadcast, user uuid.UUID) (string, string, error) {
	var resp struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	status, err := m.c.do(ctx, http.MethodPost, "/internal/v1/stage/"+broadcast.String()+"/watch", map[string]any{"user_id": user}, &resp)
	if err != nil {
		return "", "", err
	}
	if status == http.StatusNotFound || resp.Token == "" {
		return "", "", ports.ErrNotFound
	}
	return resp.URL, resp.Token, nil
}
