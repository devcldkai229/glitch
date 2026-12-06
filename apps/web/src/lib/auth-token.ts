/**
 * Identity token helpers for the NextAuth BFF (GL-ADR-065: Identity issues
 * the tokens). Server-side only: the refresh token lives in the HttpOnly
 * NextAuth cookie and never reaches browser JS. Never log tokens.
 */

import { identityUrl } from "./identity-url.ts";

export type AuthTokenResponse = {
  access_token: string;
  refresh_token?: string;
  expires_in: number;
  token_type: string;
};

const inflight = new Map<string, Promise<AuthTokenResponse>>();

/**
 * Rotates the refresh token at Identity POST /auth/token/refresh.
 * Single-flight per refresh token in this process; Identity also accepts a
 * concurrent reuse within 30 s, so two tabs refreshing together stay signed in.
 * Throws `auth_refresh_failed:<status>` (0 = network or timeout).
 */
export async function refreshAccessToken(refreshToken: string): Promise<AuthTokenResponse> {
  const existing = inflight.get(refreshToken);
  if (existing) return existing;

  const promise = (async () => {
    let res: Response;
    try {
      res = await fetch(identityUrl("/auth/token/refresh"), {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ refresh_token: refreshToken }),
        signal: AbortSignal.timeout(15_000),
      });
    } catch {
      throw new Error("auth_refresh_failed:0");
    }
    if (!res.ok) {
      throw new Error(`auth_refresh_failed:${res.status}`);
    }
    const body = (await res.json()) as AuthTokenResponse;
    if (!body.access_token) throw new Error("auth_refresh_failed:502");
    return body;
  })().finally(() => {
    inflight.delete(refreshToken);
  });

  inflight.set(refreshToken, promise);
  return promise;
}

/**
 * Identity answers 400 or 401 when the refresh token is revoked, expired or
 * reused: the session is over. Anything else (network, 5xx, timeout) is
 * transient and the next request tries again.
 */
export function refreshRejected(err: unknown): boolean {
  const m = err instanceof Error ? /^auth_refresh_failed:(\d+)$/.exec(err.message) : null;
  return m !== null && (m[1] === "400" || m[1] === "401");
}

/** Revokes the refresh-token family at Identity POST /auth/logout (best effort). */
export async function revokeRefreshToken(refreshToken: string): Promise<void> {
  const res = await fetch(identityUrl("/auth/logout"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh_token: refreshToken }),
    signal: AbortSignal.timeout(10_000),
  });
  if (!res.ok) {
    throw new Error(`auth_revoke_failed:${res.status}`);
  }
}

export type MeSnapshot = {
  userId: string;
  handle: string;
  onboardingCompleted: boolean;
  /** Saved UI language (Identity user_profiles.locale), if any. */
  locale: string | null;
  /** Saved IANA time zone (Identity user_profiles.timezone), if any. */
  timezone: string | null;
};

/** Read-only Identity GET /me for session enrichment (server-side BFF). */
export async function fetchMeSnapshot(accessToken: string): Promise<MeSnapshot | null> {
  const res = await fetch(identityUrl("/me"), {
    headers: { Authorization: `Bearer ${accessToken}` },
    signal: AbortSignal.timeout(10_000),
  });
  if (!res.ok) {
    return null;
  }
  const data = (await res.json()) as {
    id?: string;
    handle?: string;
    onboarding_completed_at?: string | null;
    locale?: string | null;
    timezone?: string | null;
  };
  if (!data.id || !data.handle) {
    return null;
  }
  return {
    userId: data.id,
    handle: data.handle,
    onboardingCompleted: Boolean(data.onboarding_completed_at),
    locale: data.locale ?? null,
    timezone: data.timezone ?? null,
  };
}
