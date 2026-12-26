// Run: cd apps/web && node --test --experimental-strip-types src/lib/bff/gateway-routes.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { boundedQuery, FORWARD_REQUEST_HEADERS, FORWARD_RESPONSE_HEADERS, matchGatewayRoute, PAYMENT_TIMEOUT_MS, TRANSLATE_TIMEOUT_MS, upstreamTimeout, validateParams } from "./gateway-routes.ts";
import { serviceUrl } from "./services.ts";

const ID = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b";

test("allows the service prefixes and re-encodes segments", () => {
  assert.deepEqual(matchGatewayRoute("community", "GET", ["v1", "communities", "my-slug"]), {
    service: "community", servicePath: "/v1/communities/my-slug", public: false,
  });
  assert.equal(matchGatewayRoute("identity", "PATCH", ["me"])?.servicePath, "/me");
  assert.equal(matchGatewayRoute("identity", "GET", ["users", "by-handle", "kai"])?.servicePath, "/users/by-handle/kai");
  assert.equal(matchGatewayRoute("notification", "POST", ["v1", "notifications", ID, "read"])?.public, false);
});

test("marks public routes", () => {
  assert.equal(matchGatewayRoute("identity", "POST", ["auth", "register"])?.public, true);
  assert.equal(matchGatewayRoute("subscription", "GET", ["v1", "plans"])?.public, true);
  assert.equal(matchGatewayRoute("subscription", "GET", ["v1", "billing", "overview"])?.public, false);
});

test("refuses internal routes, sign-in, traversal and unknown services", () => {
  for (const [svc, segs] of [
    ["community", ["internal", "v1", "authz", "check-batch"]],
    ["community", ["v1", "INTERNAL", "x"]],
    ["identity", ["internal", "users", "resolve-batch"]],
    ["identity", ["auth", "login"]],
    ["identity", ["auth", "refresh"]],
    ["community", ["v1", "..", "internal"]],
    ["community", ["v1", "a b"]],
    ["community", ["health", "live"]],
    ["messaging", ["v1", "channels"]],
    ["realtime", ["v1", "tickets"]],
    ["nope", ["v1"]],
  ] as const) {
    assert.equal(matchGatewayRoute(svc, "GET", segs), null, `${svc}/${segs.join("/")}`);
  }
  assert.equal(matchGatewayRoute("community", "TRACE", ["v1", "communities"]), null);
  assert.equal(matchGatewayRoute("community", "GET", []), null);
});

test("never forwards Authorization or cookies", () => {
  assert.ok(!FORWARD_REQUEST_HEADERS.some((h) => h === ("authorization" as string) || h === ("cookie" as string)));
});

test("bounds the query", () => {
  assert.equal(boundedQuery(new URLSearchParams("limit=20&cursor=abc")), "?limit=20&cursor=abc");
  assert.equal(boundedQuery(new URLSearchParams("x=" + "a".repeat(501))), null);
  assert.equal(boundedQuery(new URLSearchParams()), "");
});

test("service URLs prefer the direct internal URL", () => {
  assert.equal(serviceUrl("notification", "/v1/notifications", { NOTIFICATION_INTERNAL_URL: "http://127.0.0.1:8085/" }),
    "http://127.0.0.1:8085/v1/notifications");
  assert.equal(serviceUrl("subscription", "v1/plans", {}), "http://api.localhost/subscription/v1/plans");
});

test("layer 1: malformed ids are rejected before any lookup", async () => {
  const { validateParams } = await import("./gateway-routes.ts");
  const ID = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b";
  assert.equal(validateParams("community", ["v1", "communities", "pixel-forge"]), null);
  assert.equal(validateParams("community", ["v1", "communities", ID, "channels"]), null);
  assert.equal(validateParams("community", ["v1", "communities", "slug-availability"]), null);
  assert.notEqual(validateParams("community", ["v1", "communities", "-5"]), null);
  assert.notEqual(validateParams("community", ["v1", "communities", "Has_Upper"]), null);
  assert.equal(validateParams("notification", ["v1", "notifications", "unread-count"]), null);
  assert.equal(validateParams("notification", ["v1", "notifications", ID, "read"]), null);
  assert.notEqual(validateParams("notification", ["v1", "notifications", "99999999999999", "read"]), null);
  assert.notEqual(validateParams("community", ["v1", "channels", "abc123"]), null);
  assert.equal(validateParams("identity", ["users", "by-handle", "kai_ng"]), null);
  assert.equal(validateParams("identity", ["users", "by-handle", "Linh"]), null);
  assert.notEqual(validateParams("identity", ["users", "by-handle", "a"]), null);
  assert.notEqual(validateParams("identity", ["users", "by-handle", "x".repeat(40)]), null);
});

test("search: lexical search and ask follow-ups pass, the ask stream and internal routes do not", () => {
  assert.equal(matchGatewayRoute("search", "GET", ["v1", "search"])?.servicePath, "/v1/search");
  const id = "0197a0b2-1c3d-7e4f-8a9b-0c1d2e3f4a5b";
  assert.notEqual(matchGatewayRoute("search", "POST", ["v1", "ask", id, "feedback"]), null);
  assert.equal(matchGatewayRoute("search", "POST", ["v1", "ask"]), null);
  assert.equal(matchGatewayRoute("search", "POST", ["internal", "v1", "retrieve"]), null);
  assert.equal(matchGatewayRoute("search", "DELETE", ["v1", "search"]), null);
  assert.equal(validateParams("search", ["v1", "ask", "1234", "cancel"]), "ask id");
});

test("subscription webhooks are never reachable through the browser gateway", () => {
  assert.equal(matchGatewayRoute("subscription", "POST", ["v1", "webhooks", "payos"]), null);
  assert.notEqual(matchGatewayRoute("subscription", "POST", ["v1", "payment-methods"]), null);
});

test("media gateway (GL-ADR-032): only /v1/voice, never internal routes", () => {
  const id = "01a30000-0000-7000-8000-0000000000d1";
  assert.equal(matchGatewayRoute("media", "POST", ["v1", "voice", "channels", id, "join"])?.servicePath, `/v1/voice/channels/${id}/join`);
  assert.equal(matchGatewayRoute("media", "POST", ["v1", "voice", "rosters"])?.public, false);
  assert.equal(matchGatewayRoute("media", "GET", ["internal", "rtc", "admit"]), null);
  assert.equal(matchGatewayRoute("media", "POST", ["v1", "other"]), null);
  assert.equal(matchGatewayRoute("media", "DELETE", ["v1", "voice", "leave"]), null);
});

test("GLINT & LIVE gateways: v1 only, never internal routes; commerce writes are POST, PUT and DELETE (live goal)", () => {
  for (const svc of ["publishing", "broadcast", "commerce"] as const) {
    assert.equal(matchGatewayRoute(svc, "GET", ["v1", "x"])?.servicePath, "/v1/x");
    assert.equal(matchGatewayRoute(svc, "GET", ["v1", "x"])?.public, false);
    assert.equal(matchGatewayRoute(svc, "POST", ["internal", "v1", "x"]), null);
    assert.equal(matchGatewayRoute(svc, "GET", ["health", "ready"]), null);
  }
  assert.equal(matchGatewayRoute("commerce", "PATCH", ["v1", "wallet"]), null);
  assert.notEqual(matchGatewayRoute("commerce", "PUT", ["v1", "broadcasts", "01a30000-0000-7000-8000-0000000000d1", "goal"]), null);
  assert.notEqual(matchGatewayRoute("commerce", "DELETE", ["v1", "broadcasts", "01a30000-0000-7000-8000-0000000000d1", "goal"]), null);
  assert.notEqual(matchGatewayRoute("publishing", "PATCH", ["v1", "glints", "01a30000-0000-7000-8000-0000000000d1"]), null);
});

test("money routes get the longer timeout; replay and Retry-After headers reach the browser", () => {
  assert.equal(upstreamTimeout("commerce", "/v1/topups"), PAYMENT_TIMEOUT_MS);
  assert.equal(upstreamTimeout("commerce", "/v1/topups/abc/confirm"), PAYMENT_TIMEOUT_MS);
  assert.equal(upstreamTimeout("commerce", "/v1/broadcasts/b1/gifts"), PAYMENT_TIMEOUT_MS);
  assert.equal(upstreamTimeout("subscription", "/v1/invoices/i1/checkout"), PAYMENT_TIMEOUT_MS);
  assert.equal(upstreamTimeout("commerce", "/v1/wallet"), undefined);
  assert.equal(upstreamTimeout("identity", "/v1/topups"), undefined);
  assert.ok(FORWARD_RESPONSE_HEADERS.includes("idempotent-replayed"));
  assert.ok(FORWARD_RESPONSE_HEADERS.includes("retry-after"));
});

test("interpreter: translate and speech sessions pass; the caption stream and internal routes do not", () => {
  const id = "0190c3a2-1111-7000-8000-000000000001";
  assert.equal(matchGatewayRoute("interpreter", "POST", ["v1", "translate"])?.servicePath, "/v1/translate");
  assert.notEqual(matchGatewayRoute("interpreter", "GET", ["v1", "translate", "languages"]), null);
  assert.notEqual(matchGatewayRoute("interpreter", "POST", ["v1", "speech", "sessions", id, "consent"]), null);
  assert.notEqual(matchGatewayRoute("interpreter", "GET", ["v1", "speech", "channels", id, "session"]), null);
  assert.equal(matchGatewayRoute("interpreter", "GET", ["v1", "speech", "sessions", id, "captions"]), null);
  assert.equal(matchGatewayRoute("interpreter", "DELETE", ["v1", "speech", "sessions", id]), null);
  assert.equal(matchGatewayRoute("interpreter", "GET", ["health", "ready"]), null);
  assert.equal(upstreamTimeout("interpreter", "/v1/translate"), TRANSLATE_TIMEOUT_MS);
});

test("voice memory: meeting routes pass; the live events stream and other prefixes do not", () => {
  const id = "0190c3a2-1111-7000-8000-000000000001";
  assert.equal(matchGatewayRoute("voicememory", "POST", ["v1", "meetings"])?.servicePath, "/v1/meetings");
  assert.equal(matchGatewayRoute("voicememory", "POST", ["v1", "meetings", "abc", "briefing", "audio"]), null);
  assert.equal(
    matchGatewayRoute("voicememory", "GET", ["v1", "meetings", "me", "action-items"])?.servicePath,
    "/v1/meetings/me/action-items",
  );
  assert.notEqual(matchGatewayRoute("voicememory", "GET", ["v1", "meetings", id]), null);
  assert.notEqual(matchGatewayRoute("voicememory", "DELETE", ["v1", "meetings", id]), null);
  assert.notEqual(matchGatewayRoute("voicememory", "POST", ["v1", "meetings", id, "items", id, "confirm"]), null);
  assert.equal(matchGatewayRoute("voicememory", "GET", ["v1", "meetings", id, "events"]), null);
  assert.equal(matchGatewayRoute("voicememory", "PATCH", ["v1", "meetings", id]), null);
  assert.equal(matchGatewayRoute("voicememory", "GET", ["internal", "x"]), null);
  assert.equal(upstreamTimeout("voicememory", `/v1/meetings/${id}/ask`), TRANSLATE_TIMEOUT_MS);
  assert.equal(upstreamTimeout("voicememory", `/v1/meetings/${id}`), undefined);
});

test("qa: settings, suggestions, cards and stats pass; health, internal and DELETE do not", () => {
  const id = "0190c3a2-1111-7000-8000-000000000001";
  assert.equal(matchGatewayRoute("qa", "GET", ["v1", "channels", id, "qa-config"])?.servicePath, `/v1/channels/${id}/qa-config`);
  assert.notEqual(matchGatewayRoute("qa", "PUT", ["v1", "channels", id, "qa-config"]), null);
  assert.notEqual(matchGatewayRoute("qa", "GET", ["v1", "channels", id, "qa-suggestions", "mine"]), null);
  assert.notEqual(matchGatewayRoute("qa", "POST", ["v1", "suggestions", id, "promote"]), null);
  assert.notEqual(matchGatewayRoute("qa", "POST", ["v1", "questions", id, "resolve"]), null);
  assert.notEqual(matchGatewayRoute("qa", "PATCH", ["v1", "knowledge-cards", id]), null);
  assert.notEqual(matchGatewayRoute("qa", "GET", ["v1", "communities", id, "qa-stats"]), null);
  assert.equal(matchGatewayRoute("qa", "DELETE", ["v1", "knowledge-cards", id]), null);
  assert.equal(matchGatewayRoute("qa", "GET", ["health", "ready"]), null);
  assert.equal(matchGatewayRoute("qa", "GET", ["internal", "v1", "x"]), null);
  assert.equal(matchGatewayRoute("qa", "GET", ["v1", "channels", id, "internal"]), null);
});

test("catchup: catch-up, overview, daily digest, settings and feedback pass; others do not", () => {
  const id = "0190a5f0-0000-7000-8000-000000000001";
  assert.equal(matchGatewayRoute("catchup", "GET", ["v1", "communities", id, "catchup"])?.servicePath, `/v1/communities/${id}/catchup`);
  assert.notEqual(matchGatewayRoute("catchup", "GET", ["v1", "me", "catchup", "overview"]), null);
  assert.notEqual(matchGatewayRoute("catchup", "GET", ["v1", "me", "daily-digest"]), null);
  assert.notEqual(matchGatewayRoute("catchup", "PUT", ["v1", "me", "catchup-settings"]), null);
  assert.notEqual(matchGatewayRoute("catchup", "POST", ["v1", "digests", id, "feedback"]), null);
  assert.equal(matchGatewayRoute("catchup", "DELETE", ["v1", "me", "catchup-settings"]), null);
  assert.equal(matchGatewayRoute("catchup", "GET", ["v1", "me"]), null);
  assert.equal(matchGatewayRoute("catchup", "GET", ["v1", "me", "catchupx"]), null);
  assert.equal(matchGatewayRoute("catchup", "GET", ["health", "ready"]), null);
  assert.equal(matchGatewayRoute("catchup", "GET", ["v1", "communities", id, "internal"]), null);
  assert.equal(upstreamTimeout("catchup", `/v1/communities/${id}/catchup`), TRANSLATE_TIMEOUT_MS);
  assert.equal(upstreamTimeout("catchup", "/v1/me/catchup/overview"), undefined);
});

test("moderation: settings, findings and try pass; health, internal and DELETE do not", () => {
  const id = "01930000-0000-7000-8000-000000000001";
  const path = ["v1", "communities", id, "moderation"];
  assert.equal(matchGatewayRoute("moderation", "GET", path)?.servicePath, `/v1/communities/${id}/moderation`);
  assert.equal(matchGatewayRoute("moderation", "GET", path)?.public, false);
  assert.notEqual(matchGatewayRoute("moderation", "PUT", path), null);
  assert.notEqual(matchGatewayRoute("moderation", "GET", [...path, "findings"]), null);
  assert.notEqual(matchGatewayRoute("moderation", "POST", [...path, "try"]), null);
  assert.equal(matchGatewayRoute("moderation", "DELETE", path), null);
  assert.equal(matchGatewayRoute("moderation", "GET", ["health", "ready"]), null);
  assert.equal(matchGatewayRoute("moderation", "GET", ["v1", "communities", id, "internal"]), null);
  assert.equal(upstreamTimeout("moderation", `/v1/communities/${id}/moderation/try`), TRANSLATE_TIMEOUT_MS);
});

test("lens: settings, sources, bindings, pick and feedback pass; ask stream, callback and webhook do not", () => {
  const id = ID;
  assert.equal(matchGatewayRoute("lens", "GET", ["v1", "channels", id, "lens"])?.servicePath, `/v1/channels/${id}/lens`);
  assert.notEqual(matchGatewayRoute("lens", "PUT", ["v1", "channels", id, "lens"]), null);
  assert.notEqual(matchGatewayRoute("lens", "GET", ["v1", "channels", id, "lens", "sources"]), null);
  assert.notEqual(matchGatewayRoute("lens", "GET", ["v1", "channels", id, "lens", "audit"]), null);
  assert.notEqual(matchGatewayRoute("lens", "POST", ["v1", "channels", id, "lens", "github", "start"]), null);
  assert.notEqual(matchGatewayRoute("lens", "POST", ["v1", "channels", id, "lens", "bindings"]), null);
  assert.notEqual(matchGatewayRoute("lens", "POST", ["v1", "channels", id, "lens", "urls"]), null);
  assert.notEqual(matchGatewayRoute("lens", "DELETE", ["v1", "lens", "bindings", id]), null);
  assert.notEqual(matchGatewayRoute("lens", "POST", ["v1", "lens", "bindings", id, "sync"]), null);
  assert.notEqual(matchGatewayRoute("lens", "POST", ["v1", "lens", "asks", id, "feedback"]), null);
  assert.notEqual(matchGatewayRoute("lens", "GET", ["v1", "github", "pick", "Ab-c_9xYz", "repos"]), null);
  assert.equal(matchGatewayRoute("lens", "POST", ["v1", "channels", id, "lens", "ask"]), null);
  assert.equal(matchGatewayRoute("lens", "POST", ["v1", "github", "callback"]), null);
  assert.equal(matchGatewayRoute("lens", "POST", ["v1", "github", "webhook"]), null);
  assert.equal(matchGatewayRoute("lens", "PATCH", ["v1", "channels", id, "lens"]), null);
  assert.equal(matchGatewayRoute("lens", "GET", ["internal", "v1", "artifacts"]), null);
  assert.equal(validateParams("lens", ["v1", "lens", "bindings", "x'1"]), "bindings id");
  assert.equal(validateParams("lens", ["v1", "lens", "asks", "1;drop"]), "asks id");
  assert.equal(serviceUrl("lens", "/v1/x", { LENS_INTERNAL_URL: "http://127.0.0.1:8100/" }), "http://127.0.0.1:8100/v1/x");
});
