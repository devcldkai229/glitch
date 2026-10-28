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
	"github.com/devcldkai229/glitch/services/community/internal/application/banhistory"
	"github.com/devcldkai229/glitch/services/community/internal/application/banmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/getmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/joincommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/kickmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/leavecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listbans"
	"github.com/devcldkai229/glitch/services/community/internal/application/listjoinrequests"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/mypermissions"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchownnickname"
	"github.com/devcldkai229/glitch/services/community/internal/application/resolvejoinrequest"
	"github.com/devcldkai229/glitch/services/community/internal/application/unbanmember"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/google/uuid"
)

// TestMuxMembershipModerationBans exercises HTTP routes #11–#24 end-to-end via the mux.
func TestMuxMembershipModerationBans(t *testing.T) {
	t.Parallel()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey}
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	pending := uuid.Must(uuid.NewV7())
	rejectee := uuid.Must(uuid.NewV7())
	kickTarget := uuid.Must(uuid.NewV7())
	neverJoined := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"):   {ID: owner, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "member"):  {ID: member, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "pending"): {ID: pending, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "reject"):  {ID: rejectee, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "kick"):    {ID: kickTarget, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "ghost"):   {ID: neverJoined, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier:         verifier,
		Create:           &createcommunity.Handler{Users: users, Repo: repo},
		Join:             &joincommunity.Handler{Users: users, Repo: repo},
		Leave:            &leavecommunity.Handler{Users: users, Repo: repo},
		ListMembers:      &listmembers.Handler{Users: users, Repo: repo},
		GetMember:        &getmember.Handler{Users: users, Repo: repo},
		PatchOwnNickname: &patchownnickname.Handler{Users: users, Repo: repo},
		PatchMember:      &patchmember.Handler{Users: users, Repo: repo},
		ListJoinRequests: &listjoinrequests.Handler{Users: users, Repo: repo},
		ResolveJoin:      &resolvejoinrequest.Handler{Users: users, Repo: repo},
		KickMember:       &kickmember.Handler{Users: users, Repo: repo},
		BanMember:        &banmember.Handler{Users: users, Repo: repo},
		UnbanMember:      &unbanmember.Handler{Users: users, Repo: repo},
		ListBans:         &listbans.Handler{Users: users, Repo: repo},
		BanHistory:       &banhistory.Handler{Users: users, Repo: repo},
		MyPermissions:    &mypermissions.Handler{Users: users, Repo: repo},
	})

	ownerTok := signAccess(t, priv, "owner")
	memberTok := signAccess(t, priv, "member")
	pendingTok := signAccess(t, priv, "pending")
	rejectTok := signAccess(t, priv, "reject")
	kickTok := signAccess(t, priv, "kick")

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

	// Create OPEN community (owner)
	rec := do(http.MethodPost, "/v1/communities", ownerTok, `{"name":"Mux Mem","slug":"mux-mem-11-24"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("#create %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil || created.ID == "" {
		t.Fatalf("decode create: %v", err)
	}
	cid := created.ID

	// #11 join OPEN → ACTIVE
	rec = do(http.MethodPost, "/v1/communities/"+cid+"/join", memberTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ACTIVE"`) {
		t.Fatalf("#11 join %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/v1/communities/"+cid+"/join", kickTok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("#11 join kick-target %d %s", rec.Code, rec.Body.String())
	}

	// #13 list members
	rec = do(http.MethodGet, "/v1/communities/"+cid+"/members", memberTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), member.String()) {
		t.Fatalf("#13 list %d %s", rec.Code, rec.Body.String())
	}

	// #14 get member card (must expose version for mute OCC)
	rec = do(http.MethodGet, "/v1/communities/"+cid+"/members/"+member.String(), ownerTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), member.String()) {
		t.Fatalf("#14 get %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"version"`) {
		t.Fatalf("#14 get missing version: %s", rec.Body.String())
	}

	// #15 me/permissions
	rec = do(http.MethodGet, "/v1/communities/"+cid+"/me/permissions", memberTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "permissions") {
		t.Fatalf("#15 perms %d %s", rec.Code, rec.Body.String())
	}

	// #16 patch @me nickname (version starts at 1 in memRepo)
	rec = do(http.MethodPatch, "/v1/communities/"+cid+"/members/@me", memberTok, `{"version":1,"nickname":"Neo"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Neo") {
		t.Fatalf("#16 nick %d %s", rec.Code, rec.Body.String())
	}

	// #17 mod mute (owner; version now 2 after nick)
	until := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	rec = do(http.MethodPatch, "/v1/communities/"+cid+"/members/"+member.String(), ownerTok,
		fmt.Sprintf(`{"version":2,"muted_until":%q}`, until))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "muted_until") {
		t.Fatalf("#17 mute %d %s", rec.Code, rec.Body.String())
	}

	// APPROVAL community for #18–#19
	rec = do(http.MethodPost, "/v1/communities", ownerTok, `{"name":"Mux Apr","slug":"mux-apr-11-24","join_policy":"APPROVAL"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create approval %d %s", rec.Code, rec.Body.String())
	}
	var apr struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&apr)
	acid := apr.ID

	rec = do(http.MethodPost, "/v1/communities/"+acid+"/join", pendingTok, "")
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "PENDING") {
		t.Fatalf("#11 approval join %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/v1/communities/"+acid+"/join", rejectTok, "")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("#11 rejectee join %d %s", rec.Code, rec.Body.String())
	}

	// #18 list join-requests
	rec = do(http.MethodGet, "/v1/communities/"+acid+"/join-requests", ownerTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), pending.String()) {
		t.Fatalf("#18 join-requests %d %s", rec.Code, rec.Body.String())
	}

	// #19 approve + reject
	rec = do(http.MethodPost, "/v1/communities/"+acid+"/join-requests/"+pending.String()+"/approve", ownerTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ACTIVE") {
		t.Fatalf("#19 approve %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/v1/communities/"+acid+"/join-requests/"+rejectee.String()+"/reject", ownerTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "LEFT") {
		t.Fatalf("#19 reject %d %s", rec.Code, rec.Body.String())
	}

	// #20 kick
	rec = do(http.MethodPost, "/v1/communities/"+cid+"/members/"+kickTarget.String()+"/kick", ownerTok, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("#20 kick %d %s", rec.Code, rec.Body.String())
	}

	// #21 ban never-joined
	rec = do(http.MethodPut, "/v1/communities/"+cid+"/bans/"+neverJoined.String(), ownerTok, `{"reason":"spam"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ACTIVE") {
		t.Fatalf("#21 ban %d %s", rec.Code, rec.Body.String())
	}
	// double-ban → 409
	rec = do(http.MethodPut, "/v1/communities/"+cid+"/bans/"+neverJoined.String(), ownerTok, `{}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ALREADY_BANNED") {
		t.Fatalf("#21 double %d %s", rec.Code, rec.Body.String())
	}

	// #23 list bans
	rec = do(http.MethodGet, "/v1/communities/"+cid+"/bans", ownerTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), neverJoined.String()) {
		t.Fatalf("#23 list bans %d %s", rec.Code, rec.Body.String())
	}

	// #24 ban-history
	rec = do(http.MethodGet, "/v1/communities/"+cid+"/members/"+neverJoined.String()+"/ban-history", ownerTok, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ACTIVE") {
		t.Fatalf("#24 history %d %s", rec.Code, rec.Body.String())
	}

	// #22 unban
	rec = do(http.MethodDelete, "/v1/communities/"+cid+"/bans/"+neverJoined.String(), ownerTok, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("#22 unban %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/v1/communities/"+cid+"/bans", ownerTok, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), neverJoined.String()) {
		t.Fatalf("#23 after unban still listed: %s", rec.Body.String())
	}

	// #12 leave
	rec = do(http.MethodPost, "/v1/communities/"+cid+"/leave", memberTok, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("#12 leave %d %s", rec.Code, rec.Body.String())
	}
	// owner leave forbidden
	rec = do(http.MethodPost, "/v1/communities/"+cid+"/leave", ownerTok, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("#12 owner leave %d %s", rec.Code, rec.Body.String())
	}
}
