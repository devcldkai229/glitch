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

	httpapi "github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalmemberships"
	"github.com/devcldkai229/glitch/services/community/internal/application/joincommunity"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

type batchItem struct {
	ChannelID   string  `json:"channel_id"`
	Allowed     bool    `json:"allowed"`
	Bits        string  `json:"bits"`
	CommunityID *string `json:"community_id"`
}

type batchResp struct {
	Items []batchItem `json:"items"`
	TTLMS int         `json:"ttl_ms"`
}

// TestInternalAuthzBatchAndMemberships covers #58 check-batch and #60 memberships.
func TestInternalAuthzBatchAndMemberships(t *testing.T) {
	t.Parallel()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey}
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	stranger := uuid.Must(uuid.NewV7())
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
		Verifier:            verifier,
		InternalKey:         internalKey,
		InternalAuthzBatch:  &internalauthz.BatchHandler{Repo: repo},
		InternalMemberships: &internalmemberships.Handler{Repo: repo},
		Create:              &createcommunity.Handler{Users: users, Repo: repo},
		Join:                &joincommunity.Handler{Users: users, Repo: repo},
	})
	ownerTok := signAccess(t, priv, "owner")
	memberTok := signAccess(t, priv, "member")

	create := func(slug string) (uuid.UUID, uuid.UUID) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/v1/communities", strings.NewReader(fmt.Sprintf(`{"name":"B","slug":%q}`, slug)))
		req.Header.Set("Authorization", "Bearer "+ownerTok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			ID        string `json:"id"`
			GeneralID string `json:"general_id"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return uuid.MustParse(out.ID), uuid.MustParse(out.GeneralID)
	}
	joinedComm, joinedGeneral := create("batch-joined")
	otherComm, otherGeneral := create("batch-other")

	joinReq := httptest.NewRequest(http.MethodPost, "/v1/communities/"+joinedComm.String()+"/join", nil)
	joinReq.Header.Set("Authorization", "Bearer "+memberTok)
	joinRec := httptest.NewRecorder()
	mux.ServeHTTP(joinRec, joinReq)
	if joinRec.Code >= 400 {
		t.Fatalf("join=%d body=%s", joinRec.Code, joinRec.Body.String())
	}

	// A PRIVATE channel with no override: invisible to a plain member.
	privateID := uuid.Must(uuid.NewV7())
	repo.channels[privateID] = ports.ChannelDetail{
		ID: privateID, CommunityID: joinedComm, ChannelType: "TEXT", Visibility: "PRIVATE", State: "ACTIVE",
	}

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
	batchBody := func(user uuid.UUID, need string, ids ...uuid.UUID) string {
		q := make([]string, len(ids))
		for i, id := range ids {
			q[i] = fmt.Sprintf("%q", id.String())
		}
		return fmt.Sprintf(`{"user_id":%q,"channel_ids":[%s]%s}`, user, strings.Join(q, ","), need)
	}
	decodeBatch := func(t *testing.T, rec *httptest.ResponseRecorder) batchResp {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out batchResp
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	t.Run("missing_key_401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/internal/v1/authz/check-batch", strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("code=%d", rec.Code)
		}
	})

	t.Run("empty_key_config_503", func(t *testing.T) {
		bare := httpapi.NewMux(httpapi.Deps{Verifier: verifier, InternalAuthzBatch: &internalauthz.BatchHandler{Repo: repo}})
		req := httptest.NewRequest(http.MethodPost, "/internal/v1/authz/check-batch", strings.NewReader(`{}`))
		req.Header.Set("X-Glitch-Internal-Key", "anything")
		rec := httptest.NewRecorder()
		bare.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("code=%d", rec.Code)
		}
	})

	t.Run("mixed_batch_one_load_input_order", func(t *testing.T) {
		missing := uuid.Must(uuid.NewV7())
		before := repo.authzBatchCalls.Load()
		out := decodeBatch(t, doInternal(http.MethodPost, "/internal/v1/authz/check-batch",
			batchBody(member, "", otherGeneral, joinedGeneral, missing, privateID)))
		if got := repo.authzBatchCalls.Load() - before; got != 1 {
			t.Fatalf("LoadAuthzBatch calls=%d, want 1", got)
		}
		if out.TTLMS != 5000 || len(out.Items) != 4 {
			t.Fatalf("out=%+v", out)
		}
		want := []struct {
			id      uuid.UUID
			allowed bool
		}{{otherGeneral, false}, {joinedGeneral, true}, {missing, false}, {privateID, false}}
		for i, w := range want {
			it := out.Items[i]
			if it.ChannelID != w.id.String() || it.Allowed != w.allowed {
				t.Fatalf("item %d = %+v, want %s allowed=%v", i, it, w.id, w.allowed)
			}
		}
		// Denied for "not a member" and "does not exist" look identical (no existence leak).
		if out.Items[0].CommunityID != nil || out.Items[2].CommunityID != nil {
			t.Fatalf("denied items must not reveal community_id: %+v", out.Items)
		}
	})

	t.Run("owner_sees_private", func(t *testing.T) {
		out := decodeBatch(t, doInternal(http.MethodPost, "/internal/v1/authz/check-batch",
			batchBody(owner, `,"need":["VIEW_CHANNEL","SEND_MESSAGES"]`, privateID, otherGeneral)))
		if !out.Items[0].Allowed || !out.Items[1].Allowed {
			t.Fatalf("owner must see all: %+v", out.Items)
		}
	})

	t.Run("banned_member_denied_everywhere", func(t *testing.T) {
		key := joinedComm.String() + "|" + member.String()
		mem := repo.memberships[key]
		mem.Status = "BANNED"
		repo.memberships[key] = mem
		defer func() { mem.Status = "ACTIVE"; repo.memberships[key] = mem }()
		out := decodeBatch(t, doInternal(http.MethodPost, "/internal/v1/authz/check-batch",
			batchBody(member, "", joinedGeneral)))
		if out.Items[0].Allowed {
			t.Fatal("banned member must be denied")
		}
	})

	t.Run("validation_400", func(t *testing.T) {
		tooMany := make([]uuid.UUID, 101)
		for i := range tooMany {
			tooMany[i] = uuid.Must(uuid.NewV7())
		}
		cases := map[string]string{
			"empty":        batchBody(member, ""),
			"too_many":     batchBody(member, "", tooMany...),
			"duplicate":    batchBody(member, "", joinedGeneral, joinedGeneral),
			"unknown_need": batchBody(member, `,"need":["NOT_A_PERMISSION"]`, joinedGeneral),
			"bad_uuid":     fmt.Sprintf(`{"user_id":%q,"channel_ids":["nope"]}`, member),
			"bad_user":     fmt.Sprintf(`{"user_id":"nope","channel_ids":[%q]}`, joinedGeneral),
			"bad_json":     `{`,
		}
		for name, body := range cases {
			if rec := doInternal(http.MethodPost, "/internal/v1/authz/check-batch", body); rec.Code != http.StatusBadRequest {
				t.Fatalf("%s: code=%d body=%s", name, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("memberships_60", func(t *testing.T) {
		rec := doInternal(http.MethodGet, "/internal/v1/users/"+member.String()+"/memberships", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			CommunityIDs []string `json:"community_ids"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if len(out.CommunityIDs) != 1 || out.CommunityIDs[0] != joinedComm.String() {
			t.Fatalf("community_ids=%v (other=%s)", out.CommunityIDs, otherComm)
		}
	})

	t.Run("memberships_unknown_user_empty", func(t *testing.T) {
		rec := doInternal(http.MethodGet, "/internal/v1/users/"+stranger.String()+"/memberships", "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"community_ids":[]`) {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("memberships_bad_id_and_no_key", func(t *testing.T) {
		if rec := doInternal(http.MethodGet, "/internal/v1/users/nope/memberships", ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad id code=%d", rec.Code)
		}
		req := httptest.NewRequest(http.MethodGet, "/internal/v1/users/"+member.String()+"/memberships", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("no key code=%d", rec.Code)
		}
	})
}
