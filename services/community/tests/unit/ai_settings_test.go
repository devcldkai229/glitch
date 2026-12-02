package unit_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/joincommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/updatecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/google/uuid"
)

// TestPatchCommunityAISettings: owner toggles AI consent; plain members cannot;
// bad channel ids are rejected (GL-ADR-029, default off).
func TestPatchCommunityAISettings(t *testing.T) {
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
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier: verifier,
		Create:   &createcommunity.Handler{Users: users, Repo: repo},
		Join:     &joincommunity.Handler{Users: users, Repo: repo},
		Patch:    &updatecommunity.Handler{Users: users, Repo: repo},
	})
	ownerTok := signAccess(t, priv, "owner")
	memberTok := signAccess(t, priv, "member")
	do := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		var r *http.Request
		if body != "" {
			r = httptest.NewRequest(method, path, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		return rec
	}

	rec := do(http.MethodPost, "/v1/communities", ownerTok, `{"name":"AI","slug":"ai-consent"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID        string `json:"id"`
		GeneralID string `json:"general_id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if rec := do(http.MethodPost, "/v1/communities/"+created.ID+"/join", memberTok, ""); rec.Code >= 400 {
		t.Fatalf("join %d %s", rec.Code, rec.Body.String())
	}
	path := "/v1/communities/" + created.ID

	t.Run("member_forbidden", func(t *testing.T) {
		rec := do(http.MethodPatch, path, memberTok, `{"version":1,"ai":{"enabled":true}}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("want 403, got %d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("bad_channel_id", func(t *testing.T) {
		rec := do(http.MethodPatch, path, ownerTok, `{"version":1,"ai":{"enabled":true,"disabled_channel_ids":["nope"]}}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("want 400, got %d", rec.Code)
		}
	})
	t.Run("duplicate_channel_id", func(t *testing.T) {
		body := `{"version":1,"ai":{"enabled":true,"disabled_channel_ids":["` + created.GeneralID + `","` + created.GeneralID + `"]}}`
		if rec := do(http.MethodPatch, path, ownerTok, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("want 400, got %d", rec.Code)
		}
	})
	t.Run("owner_enables", func(t *testing.T) {
		body := `{"version":1,"ai":{"enabled":true,"disabled_channel_ids":["` + created.GeneralID + `"]}}`
		rec := do(http.MethodPatch, path, ownerTok, body)
		if rec.Code != http.StatusOK {
			t.Fatalf("want 200, got %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			AI struct {
				Enabled            bool     `json:"enabled"`
				DisabledChannelIDs []string `json:"disabled_channel_ids"`
			} `json:"ai"`
			Version int64 `json:"version"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if !out.AI.Enabled || len(out.AI.DisabledChannelIDs) != 1 || out.Version != 2 {
			t.Fatalf("unexpected body %+v", out)
		}
	})
	t.Run("stale_version", func(t *testing.T) {
		if rec := do(http.MethodPatch, path, ownerTok, `{"version":1,"ai":{"enabled":false}}`); rec.Code != http.StatusPreconditionFailed {
			t.Fatalf("want 412, got %d", rec.Code)
		}
	})
}
