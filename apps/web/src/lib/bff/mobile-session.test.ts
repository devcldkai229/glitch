import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  decideMobileRequest,
  hasSessionCookie,
  isMobileSessionShape,
  MAX_MOBILE_SESSION_LENGTH,
  mobileCookieHeader,
  mobileScheme,
} from "./mobile-session.ts";

const JWE = "eyJhbGciOiJkaXIiLCJlbmMiOiJBMjU2R0NNIn0..aXY.Y2lwaGVy.dGFn";

describe("isMobileSessionShape", () => {
  it("accepts a compact dir JWE", () => {
    assert.equal(isMobileSessionShape(JWE), true);
  });
  it("refuses garbage, JWS, empty and oversized values", () => {
    assert.equal(isMobileSessionShape(""), false);
    assert.equal(isMobileSessionShape(null), false);
    assert.equal(isMobileSessionShape("a.b.c"), false);
    assert.equal(isMobileSessionShape("a b.c.d.e.f"), false);
    assert.equal(isMobileSessionShape(`a..b.c.${"d".repeat(MAX_MOBILE_SESSION_LENGTH)}`), false);
  });
});

describe("hasSessionCookie", () => {
  it("finds plain, secure and chunked session cookies", () => {
    assert.equal(hasSessionCookie("next-auth.session-token=x"), true);
    assert.equal(hasSessionCookie("a=1; __Secure-next-auth.session-token.0=x"), true);
    assert.equal(hasSessionCookie("glitch_locale=vi; next-auth.csrf-token=1"), false);
    assert.equal(hasSessionCookie(null), false);
  });
});

describe("mobileCookieHeader", () => {
  it("keeps other cookies and adds the session", () => {
    assert.equal(mobileCookieHeader("glitch_locale=vi", JWE, false), `glitch_locale=vi; next-auth.session-token=${JWE}`);
  });
  it("uses the secure name on https and chunks long values", () => {
    const long = `a..b.c.${"d".repeat(8000)}`;
    const header = mobileCookieHeader(null, long, true);
    assert.match(header, /^__Secure-next-auth\.session-token\.0=/);
    assert.match(header, /; __Secure-next-auth\.session-token\.2=/);
    const joined = header.split("; ").map((p) => p.slice(p.indexOf("=") + 1)).join("");
    assert.equal(joined, long);
  });
});

describe("decideMobileRequest", () => {
  it("passes requests without the header", () => {
    assert.deepEqual(decideMobileRequest("/api/gw/community/v1/x", null, "a=1", false), { kind: "pass" });
  });
  it("passes the mobile session routes untouched", () => {
    assert.deepEqual(decideMobileRequest("/api/mobile/session/refresh", JWE, null, false), { kind: "pass" });
  });
  it("refuses the NextAuth routes, which would rotate tokens into a cookie", () => {
    for (const path of ["/api/auth/session", "/api/auth/logout", "/api/auth/password-login", "/api/auth"]) {
      const d = decideMobileRequest(path, JWE, null, false);
      assert.equal(d.kind === "reject" && d.status, 400, path);
    }
  });
  it("refuses a header together with a session cookie", () => {
    const d = decideMobileRequest("/api/gw/x", JWE, "next-auth.session-token=y", false);
    assert.equal(d.kind, "reject");
    assert.equal(d.kind === "reject" && d.status, 400);
  });
  it("refuses a malformed header", () => {
    const d = decideMobileRequest("/api/gw/x", "not-a-jwe", null, false);
    assert.equal(d.kind === "reject" && d.status, 401);
  });
  it("rewrites the cookie for a well-formed header", () => {
    assert.deepEqual(decideMobileRequest("/api/messaging/x", JWE, null, false), {
      kind: "rewrite",
      cookie: `next-auth.session-token=${JWE}`,
    });
  });
});

describe("mobileScheme", () => {
  it("defaults to glitch and refuses odd values", () => {
    assert.equal(mobileScheme(undefined), "glitch");
    assert.equal(mobileScheme("https://evil"), "glitch");
    assert.equal(mobileScheme("glitch-dev"), "glitch-dev");
  });
});
