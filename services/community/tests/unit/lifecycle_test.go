package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httpapi "github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func TestArchiveRestoreOwnerRoundTrip(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"): {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Slug: "life", Name: "Life",
		Visibility: "PUBLIC", State: "ACTIVE", Version: 1, PolicyVersion: 1,
	}
	repo.slugToID["life"] = cid
	repo.slugs["life"] = struct{}{}

	arch := &archivecommunity.Handler{Users: users, Repo: repo}
	out, err := arch.Handle(context.Background(), archivecommunity.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, ExpectedVersion: 1,
	})
	if err != nil || out.State != "ARCHIVED" || out.Version != 2 {
		t.Fatalf("archive=%+v err=%v", out, err)
	}
	rest := &restorecommunity.Handler{Users: users, Repo: repo}
	out, err = rest.Handle(context.Background(), restorecommunity.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, ExpectedVersion: 2,
	})
	if err != nil || out.State != "ACTIVE" {
		t.Fatalf("restore=%+v err=%v", out, err)
	}
}

func TestArchiveForbiddenForNonOwner(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	other := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "other"): {ID: other, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Slug: "x", Name: "X", State: "ACTIVE", Version: 1,
	}
	h := &archivecommunity.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), archivecommunity.Input{
		Issuer: testIssuer, Subject: "other", CommunityID: cid, ExpectedVersion: 1,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestDeleteRequiresRecentAuth(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"): {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Slug: "del", Name: "Del", State: "ACTIVE", Version: 1,
	}
	h := &deletecommunity.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), deletecommunity.Input{
		Issuer: testIssuer, Subject: "owner", AuthTime: time.Now().Add(-10 * time.Minute).Unix(),
		CommunityID: cid, ExpectedVersion: 1,
	})
	if err != apperrors.ErrReauthRequired {
		t.Fatalf("want reauth, got %v", err)
	}
}

func TestDeleteThenSlugAvailable(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"): {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Slug: "free-me", Name: "Free", State: "ACTIVE", Version: 1,
	}
	repo.slugToID["free-me"] = cid
	repo.slugs["free-me"] = struct{}{}
	h := &deletecommunity.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), deletecommunity.Input{
		Issuer: testIssuer, Subject: "owner", AuthTime: time.Now().Unix(),
		CommunityID: cid, ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	ok, err := repo.SlugAvailable(context.Background(), "free-me")
	if err != nil || !ok {
		t.Fatalf("slug should be free after delete: ok=%v err=%v", ok, err)
	}
}

func TestMuxLifecycleWithFixtureJWT(t *testing.T) {
	t.Parallel()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey}
	owner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "life"): {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier: verifier,
		Create:   &createcommunity.Handler{Users: users, Repo: repo},
		Archive:  &archivecommunity.Handler{Users: users, Repo: repo},
		Restore:  &restorecommunity.Handler{Users: users, Repo: repo},
		Delete:   &deletecommunity.Handler{Users: users, Repo: repo},
	})
	token := signAccess(t, priv, "life")
	req := httptest.NewRequest(http.MethodPost, "/v1/communities", strings.NewReader(`{"name":"Life","slug":"life-mux"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", rec.Code, rec.Body.String())
	}
	id := ""
	for _, h := range repo.headers {
		id = h.ID.String()
		break
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/communities/"+id+"/archive", strings.NewReader(`{"version":1}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ARCHIVED") {
		t.Fatalf("archive=%d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/communities/"+id+"/restore", strings.NewReader(`{"version":2}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ACTIVE") {
		t.Fatalf("restore=%d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodDelete, "/v1/communities/"+id, strings.NewReader(`{"version":3}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete=%d %s", rec.Code, rec.Body.String())
	}

	stale := signAccessAt(t, priv, "life", time.Now().Add(-10*time.Minute))
	cid2 := uuid.Must(uuid.NewV7())
	repo.headers[cid2] = ports.CommunityHeader{ID: cid2, OwnerUserID: owner, Slug: "stale", State: "ACTIVE", Version: 1}
	req = httptest.NewRequest(http.MethodDelete, "/v1/communities/"+cid2.String(), strings.NewReader(`{"version":1}`))
	req.Header.Set("Authorization", "Bearer "+stale)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "REAUTH_REQUIRED") {
		t.Fatalf("stale delete=%d %s", rec.Code, rec.Body.String())
	}
}
