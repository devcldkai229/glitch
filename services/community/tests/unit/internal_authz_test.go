package unit_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httpapi "github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/joincommunity"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/google/uuid"
)

func TestInternalAuthzAndChannel(t *testing.T) {
	t.Parallel()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey}
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"):  {ID: owner, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "member"): {ID: member, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	const internalKey = "test-community-internal-key"
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier:        verifier,
		InternalKey:     internalKey,
		InternalAuthz:   &internalauthz.Handler{Repo: repo},
		InternalChannel: &internalchannel.Handler{Repo: repo},
		Create:          &createcommunity.Handler{Users: users, Repo: repo},
		Join:            &joincommunity.Handler{Users: users, Repo: repo},
	})

	ownerTok := signAccess(t, priv, "owner")
	memberTok := signAccess(t, priv, "member")

	createReq := httptest.NewRequest(http.MethodPost, "/v1/communities", strings.NewReader(`{"name":"Authz","slug":"authz-internal"}`))
	createReq.Header.Set("Authorization", "Bearer "+ownerTok)
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	mux.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		ID        string `json:"id"`
		GeneralID string `json:"general_id"`
	}
	if err := json.NewDecoder(createRec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	communityID := uuid.MustParse(created.ID)
	channelID := uuid.MustParse(created.GeneralID)

	joinReq := httptest.NewRequest(http.MethodPost, "/v1/communities/"+communityID.String()+"/join", nil)
	joinReq.Header.Set("Authorization", "Bearer "+memberTok)
	joinRec := httptest.NewRecorder()
	mux.ServeHTTP(joinRec, joinReq)
	if joinRec.Code != http.StatusOK && joinRec.Code != http.StatusCreated && joinRec.Code != http.StatusNoContent {
		// mem join may return 200 with body
		if joinRec.Code >= 400 {
			t.Fatalf("join=%d body=%s", joinRec.Code, joinRec.Body.String())
		}
	}

	t.Run("missing_key_401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/internal/v1/authz/check", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("code=%d", rec.Code)
		}
	})

	t.Run("empty_key_config_503", func(t *testing.T) {
		bare := httpapi.NewMux(httpapi.Deps{
			Verifier:        verifier,
			InternalAuthz:   &internalauthz.Handler{Repo: repo},
			InternalChannel: &internalchannel.Handler{Repo: repo},
		})
		req := httptest.NewRequest(http.MethodGet, "/internal/v1/channels/"+channelID.String(), nil)
		req.Header.Set("X-Glitch-Internal-Key", "anything")
		rec := httptest.NewRecorder()
		bare.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("code=%d", rec.Code)
		}
	})

	doInternal := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		var r *http.Request
		if body != "" {
			r = httptest.NewRequest(method, path, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		r.Header.Set("X-Glitch-Internal-Key", internalKey)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		return rec
	}

	t.Run("authz_allowed_send", func(t *testing.T) {
		body := fmt.Sprintf(`{"user_id":%q,"channel_id":%q,"need":["SEND_MESSAGES","VIEW_CHANNEL"]}`, member.String(), channelID.String())
		rec := doInternal(http.MethodPost, "/internal/v1/authz/check", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			Allowed     bool   `json:"allowed"`
			CommunityID string `json:"community_id"`
			ChannelType string `json:"channel_type"`
			TTLMS       int    `json:"ttl_ms"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if !out.Allowed {
			t.Fatalf("expected allowed: %s", rec.Body.String())
		}
		if out.CommunityID != communityID.String() {
			t.Fatalf("community_id=%s", out.CommunityID)
		}
		if out.TTLMS != 5000 {
			t.Fatalf("ttl_ms=%d", out.TTLMS)
		}
		if out.ChannelType == "" {
			t.Fatal("channel_type empty")
		}
	})

	t.Run("authz_muted_strips_send", func(t *testing.T) {
		until := time.Now().UTC().Add(time.Hour)
		key := communityID.String() + "|" + member.String()
		row := repo.memberRows[key]
		row.MutedUntil = &until
		repo.memberRows[key] = row

		body := fmt.Sprintf(`{"user_id":%q,"channel_id":%q,"need":["SEND_MESSAGES"]}`, member.String(), channelID.String())
		rec := doInternal(http.MethodPost, "/internal/v1/authz/check", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			Allowed bool     `json:"allowed"`
			Missing []string `json:"missing"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if out.Allowed {
			t.Fatal("muted member must not SEND_MESSAGES")
		}
		row.MutedUntil = nil
		repo.memberRows[key] = row
	})

	t.Run("authz_unknown_channel", func(t *testing.T) {
		missing := uuid.Must(uuid.NewV7())
		body := fmt.Sprintf(`{"user_id":%q,"channel_id":%q,"need":["VIEW_CHANNEL"]}`, member.String(), missing.String())
		rec := doInternal(http.MethodPost, "/internal/v1/authz/check", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d", rec.Code)
		}
		var out struct {
			Allowed bool `json:"allowed"`
		}
		_ = json.NewDecoder(rec.Body).Decode(&out)
		if out.Allowed {
			t.Fatal("missing channel must be denied")
		}
	})

	t.Run("get_channel_59", func(t *testing.T) {
		rec := doInternal(http.MethodGet, "/internal/v1/channels/"+channelID.String(), "")
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			CommunityID string `json:"community_id"`
			State       string `json:"state"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if out.CommunityID != communityID.String() || out.State != "ACTIVE" {
			t.Fatalf("out=%+v", out)
		}
	})

	t.Run("get_channel_missing", func(t *testing.T) {
		rec := doInternal(http.MethodGet, "/internal/v1/channels/"+uuid.Must(uuid.NewV7()).String(), "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("code=%d", rec.Code)
		}
	})
}
