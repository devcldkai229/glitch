package unit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/media/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/media/internal/application/voice"
	"github.com/devcldkai229/glitch/services/media/internal/ports"
)

type leaseStore struct {
	ports.Store
	active map[uuid.UUID]*ports.Participant
}

func (s leaseStore) ActiveByUser(_ context.Context, id uuid.UUID) (*ports.Participant, error) {
	return s.active[id], nil
}

// GL-ADR-036: Cosmetics asks Media whether a user is really in a voice room.
func TestInternalVoiceOfUser(t *testing.T) {
	t.Parallel()
	inRoom, idle, channel := uuid.New(), uuid.New(), uuid.New()
	svc := &voice.Service{Store: leaseStore{active: map[uuid.UUID]*ports.Participant{
		inRoom: {UserID: inRoom, ChannelID: channel, State: "CONNECTED"},
	}}}
	get := func(key, cfgKey string, id uuid.UUID) *httptest.ResponseRecorder {
		mux := httpapi.NewMux(httpapi.Deps{Voice: svc, InternalKey: cfgKey})
		r := httptest.NewRequest(http.MethodGet, "/internal/v1/voice/users/"+id.String(), nil)
		if key != "" {
			r.Header.Set("X-Glitch-Internal-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if w := get("", "secret", inRoom); w.Code != http.StatusUnauthorized {
		t.Fatalf("missing key: %d", w.Code)
	}
	if w := get("wrong", "secret", inRoom); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key: %d", w.Code)
	}
	if w := get("secret", "", inRoom); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured: %d", w.Code)
	}
	w := get("secret", "secret", inRoom)
	var body struct {
		Connected bool   `json:"connected"`
		ChannelID string `json:"channel_id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != http.StatusOK || !body.Connected || body.ChannelID != channel.String() {
		t.Fatalf("in room: %d %s", w.Code, w.Body.String())
	}
	w = get("secret", "secret", idle)
	body = struct {
		Connected bool   `json:"connected"`
		ChannelID string `json:"channel_id"`
	}{}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != http.StatusOK || body.Connected {
		t.Fatalf("idle: %d %s", w.Code, w.Body.String())
	}
}
