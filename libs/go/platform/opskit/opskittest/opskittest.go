// Package opskittest serves a service's /ops/v1 routes in a test: it signs
// ops tokens with a throwaway key and answers introspection and approvals.
package opskittest

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
)

const issuer = "https://ops.test.glitch.local"

// Harness is a service's ops surface behind a fake Identity.
type Harness struct {
	t       *testing.T
	Kit     *opskit.Kit
	Handler http.Handler
	Staff   uuid.UUID
	Session uuid.UUID
	// Approved decides a claim; nil refuses every approval.
	Approved  func(c opsauth.Claim) bool
	Completed []bool
	// Inactive makes introspection answer "session revoked".
	Inactive bool
	key      *rsa.PrivateKey
}

// New builds the harness; mount registers the service's routes.
func New(t *testing.T, service, schema string, pool *pgxpool.Pool, mount func(mux *http.ServeMux, k *opskit.Kit)) *Harness {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	h := &Harness{t: t, Staff: uuid.Must(uuid.NewV7()), Session: uuid.Must(uuid.NewV7()), key: key}
	k := opskit.New(opskit.Config{Service: service, Issuer: issuer, IdentityURL: "http://127.0.0.1:1", ServiceKey: "k"}, pool, schema)
	k.Guard.Verifier = &opsauth.Verifier{Issuer: issuer, Keys: func(context.Context, string) (*rsa.PublicKey, error) { return &key.PublicKey, nil }}
	k.Guard.Introspect = fake{h}
	k.Guard.Approvals = fake{h}
	h.Kit = k
	h.Handler = k.Wrap(http.NotFoundHandler(), mount)
	return h
}

type fake struct{ h *Harness }

func (f fake) Introspect(_ context.Context, in opsauth.IntrospectRequest) (opsauth.Decision, error) {
	if f.h.Inactive {
		return opsauth.Decision{StaffID: in.StaffID, DeniedReason: opsauth.DeniedSessionInactive}, nil
	}
	return opsauth.Decision{Active: true, Allowed: true, StaffID: in.StaffID, PolicyVersion: opsauth.PolicyVersion, MFAAt: time.Now().Unix()}, nil
}

func (f fake) Claim(_ context.Context, id uuid.UUID, c opsauth.Claim) (opsauth.Claimed, error) {
	if f.h.Approved == nil || !f.h.Approved(c) {
		return opsauth.Claimed{}, opsauth.ErrApprovalInvalid
	}
	return opsauth.Claimed{ID: id, ReasonCode: "USER_REQUEST", ReasonNote: "approved in test", ApproverID: uuid.Must(uuid.NewV7())}, nil
}

func (f fake) Complete(_ context.Context, _ uuid.UUID, executed bool, _ uuid.UUID) error {
	f.h.Completed = append(f.h.Completed, executed)
	return nil
}

// Header is one extra request header ("" removes the default).
type Header struct{ Name, Value string }

// Do calls a route as a holder of role (role "" sends no token).
func (h *Harness) Do(method, path, role string, body any, extra ...Header) (int, map[string]any) {
	h.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			h.t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, &buf)
	if role != "" {
		now := time.Now()
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": issuer, "aud": opsauth.Audience, "client_id": opsauth.Audience, "token_use": opsauth.TokenUse,
			"sub": h.Staff.String(), "sid": h.Session.String(), "roles": []string{role}, "perm_ver": opsauth.PolicyVersion,
			"auth_time": now.Unix(), "mfa_at": now.Unix(), "amr": []string{"pwd", "otp"},
			"iat": now.Unix(), "nbf": now.Add(-time.Second).Unix(), "exp": now.Add(time.Minute).Unix(), "jti": uuid.NewString(),
		})
		tok.Header["kid"] = "k1"
		s, err := tok.SignedString(h.key)
		if err != nil {
			h.t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+s)
	}
	if method != http.MethodGet {
		r.Header.Set(opsauth.HeaderReason, "USER_REQUEST")
		r.Header.Set(opsauth.HeaderIdempotency, uuid.NewString())
	}
	for _, x := range extra {
		r.Header.Del(x.Name)
		if x.Value != "" {
			r.Header.Set(x.Name, x.Value)
		}
	}
	w := httptest.NewRecorder()
	h.Handler.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// Audits counts the audit rows of an action with an outcome.
func (h *Harness) Audits(action, outcome string) int {
	h.t.Helper()
	var n int
	if err := h.Kit.Pool.QueryRow(context.Background(), `SELECT count(*) FROM `+h.Kit.Schema+`.ops_audit WHERE action = $1 AND outcome = $2`,
		action, outcome).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}
