/**
 * Lightweight unit checks for Cognito token helpers (no live Cognito).
 * Run via: pnpm exec tsx --test src/lib/cognito-token.test.ts
 * or included when a test runner is added; typechecked with tsc.
 */
import assert from "node:assert/strict";
import { describe, it, mock } from "node:test";

import {
  cognitoHostedLogoutUrl,
  refreshAccessToken,
  revokeRefreshToken,
} from "./cognito-token.ts";

describe("cognitoHostedLogoutUrl", () => {
  it("builds logout URL with client_id and logout_uri", () => {
    const url = cognitoHostedLogoutUrl({
      domain: "glitch-dev-auth.auth.ap-southeast-1.amazoncognito.com",
      clientId: "abc",
      logoutUri: "http://localhost:3000",
    });
    assert.ok(url.includes("client_id=abc"));
    assert.ok(url.includes("logout_uri="));
    assert.ok(url.startsWith("https://glitch-dev-auth.auth."));
  });
});

describe("refreshAccessToken", () => {
  it("posts refresh_token grant and returns tokens", async () => {
    const original = globalThis.fetch;
    globalThis.fetch = mock.fn(async () =>
      Response.json({
        access_token: "new-access",
        expires_in: 3600,
        token_type: "Bearer",
      }),
    ) as typeof fetch;

    try {
      const out = await refreshAccessToken({
        issuer: "https://cognito-idp.ap-southeast-1.amazonaws.com/pool",
        clientId: "client",
        refreshToken: "refresh-1",
      });
      assert.equal(out.access_token, "new-access");
      assert.equal(out.expires_in, 3600);
    } finally {
      globalThis.fetch = original;
    }
  });

  it("fails closed on non-OK", async () => {
    const original = globalThis.fetch;
    globalThis.fetch = mock.fn(async () =>
      new Response("nope", { status: 400 }),
    ) as typeof fetch;

    try {
      await assert.rejects(
        () =>
          refreshAccessToken({
            issuer: "https://cognito-idp.ap-southeast-1.amazonaws.com/pool",
            clientId: "client",
            refreshToken: "bad",
          }),
        /cognito_refresh_failed:400/,
      );
    } finally {
      globalThis.fetch = original;
    }
  });
});

describe("revokeRefreshToken", () => {
  it("accepts 200", async () => {
    const original = globalThis.fetch;
    globalThis.fetch = mock.fn(async () => new Response(null, { status: 200 })) as typeof fetch;
    try {
      await revokeRefreshToken({
        issuer: "https://cognito-idp.ap-southeast-1.amazonaws.com/pool",
        clientId: "client",
        refreshToken: "r",
      });
    } finally {
      globalThis.fetch = original;
    }
  });
});
