/**
 * Unit checks for the Identity token helpers (no live Identity).
 * Run: node --test --experimental-strip-types src/lib/auth-token.test.ts
 */
import assert from "node:assert/strict";
import { describe, it, mock } from "node:test";

import { refreshAccessToken, refreshRejected, revokeRefreshToken } from "./auth-token.ts";

process.env.IDENTITY_INTERNAL_URL = "http://identity.test";

function withFetch(fn: typeof fetch) {
  const original = globalThis.fetch;
  const m = mock.fn(fn);
  globalThis.fetch = m as unknown as typeof fetch;
  return { m, restore: () => (globalThis.fetch = original) };
}

describe("refreshAccessToken", () => {
  it("posts the refresh token to Identity and returns the rotated pair", async () => {
    const { m, restore } = withFetch(async () =>
      Response.json({ access_token: "a2", refresh_token: "r2", expires_in: 900, token_type: "Bearer" }),
    );
    try {
      const out = await refreshAccessToken("r1");
      assert.equal(out.access_token, "a2");
      assert.equal(out.refresh_token, "r2");
      const [url, init] = m.mock.calls[0].arguments as [string, RequestInit];
      assert.equal(url, "http://identity.test/auth/token/refresh");
      assert.deepEqual(JSON.parse(String(init.body)), { refresh_token: "r1" });
    } finally {
      restore();
    }
  });

  it("shares one request between concurrent callers", async () => {
    const { m, restore } = withFetch(async () =>
      Response.json({ access_token: "a", refresh_token: "r", expires_in: 900, token_type: "Bearer" }),
    );
    try {
      await Promise.all([refreshAccessToken("same"), refreshAccessToken("same")]);
      assert.equal(m.mock.callCount(), 1);
    } finally {
      restore();
    }
  });

  it("401 is a rejection; 503 and network errors are transient", async () => {
    for (const [status, rejected] of [[401, true], [400, true], [503, false]] as const) {
      const { restore } = withFetch(async () => Response.json({ error: "x" }, { status }));
      try {
        await assert.rejects(refreshAccessToken(`t${status}`), (err) => refreshRejected(err) === rejected);
      } finally {
        restore();
      }
    }
    const { restore } = withFetch(async () => {
      throw new TypeError("fetch failed");
    });
    try {
      await assert.rejects(refreshAccessToken("net"), (err) => !refreshRejected(err));
    } finally {
      restore();
    }
  });
});

describe("revokeRefreshToken", () => {
  it("posts to /auth/logout", async () => {
    const { m, restore } = withFetch(async () => new Response(null, { status: 204 }));
    try {
      await revokeRefreshToken("r");
      assert.equal((m.mock.calls[0].arguments as [string])[0], "http://identity.test/auth/logout");
    } finally {
      restore();
    }
  });
});
