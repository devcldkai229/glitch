package integration_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/subscription/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/paymentsim"
	"github.com/devcldkai229/glitch/services/subscription/internal/auth"
)

const (
	entKey   = "integration-entitlements-key-000000"
	quotaKey = "integration-quota-key-0000000000000"
	clientID = "subscription-test-client"
)

func TestHTTPContract(t *testing.T) {
	e := newEnv(t)
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	token := func(sub string) string {
		s, _ := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"sub": sub, "iss": iss, "client_id": clientID, "token_use": "access",
			"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
		}).SignedString(priv)
		return s
	}
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier: &auth.StaticVerifier{Issuer: iss, ClientID: clientID, PublicKey: &priv.PublicKey},
		Billing:  e.billing, Manage: e.manage, Payments: &paymentsim.Handler{Enabled: false},
		Entitlements: e.resolver, Quota: e.quota, EntitlementsKey: entKey, QuotaKey: quotaKey,
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	do := func(method, path, body string, hdr map[string]string) (*http.Response, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}
	bearer := func(sub string) map[string]string { return map[string]string{"Authorization": "Bearer " + token(sub)} }

	// #1 is public and cacheable.
	resp, out := do("GET", "/v1/plans?scope=USER", "", nil)
	if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") == "" || len(out["items"].([]any)) != 2 {
		t.Fatalf("plans: %d %v", resp.StatusCode, out)
	}
	if r, _ := do("GET", "/v1/plans?scope=USER", "", map[string]string{"If-None-Match": resp.Header.Get("ETag")}); r.StatusCode != 304 {
		t.Fatalf("plans ETag: %d", r.StatusCode)
	}
	if r, _ := do("GET", "/v1/plans?scope=COMMUNITY", "", map[string]string{"If-None-Match": resp.Header.Get("ETag")}); r.StatusCode != 200 {
		t.Fatalf("another scope must not match the ETag: %d", r.StatusCode)
	}
	if r, _ := do("GET", "/v1/plans?scope=NOPE", "", nil); r.StatusCode != 400 {
		t.Fatalf("bad scope: %d", r.StatusCode)
	}

	// #2 needs a token; FREE without a subscription.
	if r, _ := do("GET", "/v1/me/billing", "", nil); r.StatusCode != 401 {
		t.Fatalf("no token: %d", r.StatusCode)
	}
	resp, out = do("GET", "/v1/me/billing", "", bearer("user"))
	if resp.StatusCode != 200 || out["subscription"] != nil || out["plan"].(map[string]any)["code"] != "FREE" {
		t.Fatalf("me billing: %d %v", resp.StatusCode, out)
	}

	// #4 requires Idempotency-Key; 201 then 200 on replay; ETag carries the version.
	body := `{"subscriber_type":"USER","subscriber_id":"` + e.user.String() + `","plan_code":"PLUS"}`
	if r, _ := do("POST", "/v1/subscriptions", body, bearer("user")); r.StatusCode != 400 {
		t.Fatalf("missing Idempotency-Key: %d", r.StatusCode)
	}
	key := map[string]string{"Authorization": "Bearer " + token("user"), "Idempotency-Key": uuid.NewString()}
	resp, out = do("POST", "/v1/subscriptions", body, key)
	if resp.StatusCode != 201 || out["status"] != "TRIALING" || resp.Header.Get("ETag") == "" {
		t.Fatalf("subscribe: %d %v", resp.StatusCode, out)
	}
	subID := out["id"].(string)
	if r, _ := do("POST", "/v1/subscriptions", body, key); r.StatusCode != 200 {
		t.Fatalf("replay: %d", r.StatusCode)
	}
	if r, _ := do("POST", "/v1/subscriptions", `{"subscriber_type":"USER","subscriber_id":"`+e.user.String()+`","plan_code":"PLUS","extra":1}`,
		map[string]string{"Authorization": "Bearer " + token("user"), "Idempotency-Key": uuid.NewString()}); r.StatusCode != 400 {
		t.Fatalf("unknown fields must be rejected: %d", r.StatusCode)
	}

	// Commands require If-Match.
	if r, _ := do("POST", "/v1/subscriptions/"+subID+"/cancel", "", bearer("user")); r.StatusCode != 428 {
		t.Fatalf("cancel without If-Match: %d", r.StatusCode)
	}
	if r, _ := do("POST", "/v1/subscriptions/"+subID+"/cancel", "", map[string]string{"Authorization": "Bearer " + token("mod"), "If-Match": `"1"`}); r.StatusCode != 404 {
		t.Fatalf("someone else's subscription: %d", r.StatusCode)
	}
	resp, out = do("POST", "/v1/subscriptions/"+subID+"/cancel", "", map[string]string{"Authorization": "Bearer " + token("user"), "If-Match": `"1"`})
	if resp.StatusCode != 200 || out["cancel_at_period_end"] != true {
		t.Fatalf("cancel: %d %v", resp.StatusCode, out)
	}
	if r, _ := do("POST", "/v1/subscriptions/"+subID+"/resume", "", map[string]string{"Authorization": "Bearer " + token("user"), "If-Match": `"1"`}); r.StatusCode != 412 {
		t.Fatalf("stale If-Match: %d", r.StatusCode)
	}
	resp, out = do("GET", "/v1/subscriptions/"+subID+"/transitions?limit=1", "", bearer("user"))
	if resp.StatusCode != 200 || len(out["items"].([]any)) != 1 || out["next_cursor"] == nil {
		t.Fatalf("transitions page 1: %d %v", resp.StatusCode, out)
	}
	resp, out = do("GET", "/v1/subscriptions/"+subID+"/transitions?limit=1&cursor="+out["next_cursor"].(string), "", bearer("user"))
	if resp.StatusCode != 200 || len(out["items"].([]any)) != 1 || out["items"].([]any)[0].(map[string]any)["cause"] != "SUBSCRIBE" {
		t.Fatalf("transitions page 2: %d %v", resp.StatusCode, out)
	}

	// #12 is invisible when the simulator is off.
	if r, _ := do("POST", "/v1/dev/payment-simulator/invoices/"+uuid.NewString(), `{"outcome":"SUCCEEDED","event_key":"`+uuid.NewString()+`"}`, bearer("user")); r.StatusCode != 404 {
		t.Fatalf("simulator disabled: %d", r.StatusCode)
	}

	// Internal keys are scoped: entitlements key cannot reserve quota and vice versa.
	resolve := `{"subscriber_type":"USER","subscriber_id":"` + e.user.String() + `","features":["community.owned_max","nope.feature"]}`
	if r, _ := do("POST", "/internal/v1/entitlements/resolve", resolve, map[string]string{"X-Glitch-Internal-Key": quotaKey}); r.StatusCode != 401 {
		t.Fatalf("quota key on resolve: %d", r.StatusCode)
	}
	resp, out = do("POST", "/internal/v1/entitlements/resolve", resolve, map[string]string{"X-Glitch-Internal-Key": entKey})
	features, _ := out["features"].(map[string]any)
	if resp.StatusCode != 200 || features["community.owned_max"].(map[string]any)["limit"].(float64) != 50 ||
		features["nope.feature"].(map[string]any)["allowed"] != false {
		t.Fatalf("resolve: %d %v", resp.StatusCode, out)
	}
	reserve := `{"operation_key":"` + uuid.NewString() + `","subscriber_type":"USER","subscriber_id":"` + e.user.String() + `","feature":"ai.tokens_month","units":10}`
	if r, _ := do("POST", "/internal/v1/quota/reserve", reserve, map[string]string{"X-Glitch-Internal-Key": entKey}); r.StatusCode != 401 {
		t.Fatalf("entitlements key on quota: %d", r.StatusCode)
	}
	if r, _ := do("POST", "/internal/v1/quota/reserve", reserve, map[string]string{"X-Glitch-Internal-Key": quotaKey}); r.StatusCode != 201 {
		t.Fatalf("reserve with quota key: %d", r.StatusCode)
	}
	if r, _ := do("POST", "/internal/v1/quota/reserve", reserve, bearer("user")); r.StatusCode != 401 {
		t.Fatalf("user token is not an internal credential: %d", r.StatusCode)
	}
}
