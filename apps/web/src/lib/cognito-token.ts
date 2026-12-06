/**
 * Cognito OAuth token helpers for the NextAuth BFF (public app client).
 * Never log tokens or refresh tokens.
 */

import { identityUrl } from "./identity-url.ts";

export type CognitoTokenResponse = {
  access_token: string;
  id_token?: string;
  refresh_token?: string;
  expires_in: number;
  token_type: string;
};

const inflight = new Map<string, Promise<CognitoTokenResponse>>();

function tokenEndpoint(issuer: string): string {
  return `${issuer.replace(/\/$/, "")}/oauth2/token`;
}

/**
 * Refresh access token via Cognito oauth2/token (public client, no secret).
 * Single-flight per refresh token to avoid concurrent refresh storms.
 */
export async function refreshAccessToken(opts: {
  issuer: string;
  clientId: string;
  refreshToken: string;
}): Promise<CognitoTokenResponse> {
  const key = opts.refreshToken;
  const existing = inflight.get(key);
  if (existing) {
    return existing;
  }

  const promise = (async () => {
    const body = new URLSearchParams({
      grant_type: "refresh_token",
      client_id: opts.clientId,
      refresh_token: opts.refreshToken,
    });

    const res = await fetch(tokenEndpoint(opts.issuer), {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body,
      signal: AbortSignal.timeout(15_000),
    });

    if (!res.ok) {
      throw new Error(`cognito_refresh_failed:${res.status}`);
    }
    return (await res.json()) as CognitoTokenResponse;
  })().finally(() => {
    inflight.delete(key);
  });

  inflight.set(key, promise);
  return promise;
}

/** Best-effort revoke refresh token (public client). */
export async function revokeRefreshToken(opts: {
  issuer: string;
  clientId: string;
  refreshToken: string;
}): Promise<void> {
  const body = new URLSearchParams({
    token: opts.refreshToken,
    client_id: opts.clientId,
  });
  const res = await fetch(`${opts.issuer.replace(/\/$/, "")}/oauth2/revoke`, {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body,
    signal: AbortSignal.timeout(10_000),
  });
  // Cognito returns 200 even for already-revoked; non-2xx is best-effort only.
  if (!res.ok && res.status !== 400) {
    throw new Error(`cognito_revoke_failed:${res.status}`);
  }
}

/** Hosted UI logout URL (clears Cognito browser cookie for federated sessions). */
export function cognitoHostedLogoutUrl(opts: {
  domain: string;
  clientId: string;
  logoutUri: string;
}): string {
  const u = new URL(`https://${opts.domain}/logout`);
  u.searchParams.set("client_id", opts.clientId);
  u.searchParams.set("logout_uri", opts.logoutUri);
  return u.toString();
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
export async function fetchMeSnapshot(
  accessToken: string,
): Promise<MeSnapshot | null> {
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
