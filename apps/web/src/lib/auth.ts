import type { NextAuthOptions, User } from "next-auth";
import CredentialsProvider from "next-auth/providers/credentials";
import CognitoProvider from "next-auth/providers/cognito";
import { headers } from "next/headers";

import {
  fetchMeSnapshot,
  refreshAccessToken,
} from "@/lib/cognito-token";
import { identityUrl } from "@/lib/identity-url";
import { deviceLabel, newSessionId, sessionHash } from "@/lib/session-device";

declare module "next-auth" {
  interface Session {
    accessToken?: string;
    error?: string;
    onboardingCompleted?: boolean;
    userId?: string;
    handle?: string;
    /** SHA-256 of the app session id (not a secret; selects this device). */
    sessionHash?: string;
  }

  interface User {
    accessToken?: string;
    refreshToken?: string;
    expiresIn?: number;
    idToken?: string;
  }
}

declare module "next-auth/jwt" {
  interface JWT {
    accessToken?: string;
    accessTokenExpires?: number;
    refreshToken?: string;
    error?: string;
    onboardingCompleted?: boolean;
    userId?: string;
    handle?: string;
    profileFetchedAt?: number;
    /** Opaque app session id (SESSIONS.md); only its hash leaves the BFF. */
    sid?: string;
    sessionCheckedAt?: number;
  }
}

/** How often the BFF asks Identity whether this session was revoked. */
const SESSION_CHECK_MS = 60_000;

/**
 * Ends the session when it was revoked from another device (or the account
 * can no longer sign in). Fails open on errors: Identity still verifies
 * every API call, this only shortens a revoked session's life.
 */
async function checkRevoked(token: { accessToken?: string; sid?: string; sessionCheckedAt?: number }): Promise<boolean> {
  if (!token.accessToken || !token.sid) return false;
  if (token.sessionCheckedAt && Date.now() - token.sessionCheckedAt < SESSION_CHECK_MS) return false;
  token.sessionCheckedAt = Date.now();
  try {
    const res = await fetch(identityUrl("/me/sessions/touch"), {
      method: "POST",
      headers: { Authorization: `Bearer ${token.accessToken}`, "X-Glitch-Session-Hash": sessionHash(token.sid) },
      signal: AbortSignal.timeout(3_000),
    });
    if (!res.ok) return false;
    return ((await res.json()) as { revoked?: boolean }).revoked === true;
  } catch {
    return false;
  }
}

/**
 * Registers a new app session with Identity (devices list, revoke from
 * another device, logout marks it ended), as the password sign-in does.
 * Best effort: signing in still works if Identity is slow.
 */
async function registerSession(accessToken: string, sid: string) {
  let ua: string | null = null;
  try {
    ua = (await headers()).get("user-agent");
  } catch {
    /* outside a request scope */
  }
  try {
    await fetch(identityUrl("/me/sessions"), {
      method: "POST",
      headers: {
        Authorization: `Bearer ${accessToken}`,
        "Content-Type": "application/json",
        "X-Glitch-Session-Hash": sessionHash(sid),
      },
      body: JSON.stringify({ device_label: deviceLabel(ua) }),
      signal: AbortSignal.timeout(5_000),
    });
  } catch {
    /* the device just won't be listed */
  }
}

/**
 * Cognito answers 400 (invalid_grant) or 401 when the refresh token is
 * revoked or expired: the session is over. Anything else (network, 5xx,
 * timeout) is transient and the next request tries again.
 */
function refreshRejected(err: unknown): boolean {
  const m = err instanceof Error ? /^cognito_refresh_failed:(\d+)$/.exec(err.message) : null;
  return m !== null && (m[1] === "400" || m[1] === "401");
}

const cognitoClientId = process.env.COGNITO_CLIENT_ID ?? "";
const cognitoIssuer = process.env.COGNITO_ISSUER ?? "";

type TokenCarrier = {
  accessToken?: string;
  onboardingCompleted?: boolean;
  userId?: string;
  handle?: string;
  profileFetchedAt?: number;
};

async function enrichFromIdentity(token: TokenCarrier, force = false) {
  if (!token.accessToken) return;
  const stale =
    !token.profileFetchedAt ||
    Date.now() - token.profileFetchedAt > 5 * 60_000;
  if (!force && !stale && token.userId) return;

  const me = await fetchMeSnapshot(token.accessToken);
  if (!me) return;
  token.userId = me.userId;
  token.handle = me.handle;
  token.onboardingCompleted = me.onboardingCompleted;
  token.profileFetchedAt = Date.now();
}

function applyTokens(
  token: {
    accessToken?: string;
    refreshToken?: string;
    accessTokenExpires?: number;
    error?: string;
  } & TokenCarrier,
  access: string,
  refresh: string | undefined,
  expiresInSec: number,
) {
  token.accessToken = access;
  if (refresh) {
    token.refreshToken = refresh;
  }
  token.accessTokenExpires = Date.now() + expiresInSec * 1000;
  token.error = undefined;
}

/**
 * Server-side call to Identity POST /auth/login (never from browser axios).
 */
async function identityPasswordLogin(
  email: string,
  password: string,
): Promise<User> {
  const res = await fetch(identityUrl("/auth/login"), {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json" },
    body: JSON.stringify({ email, password }),
    signal: AbortSignal.timeout(15_000),
  });

  let body: {
    error?: string;
    access_token?: string;
    id_token?: string;
    refresh_token?: string;
    expires_in?: number;
    token_type?: string;
  } = {};
  try {
    body = (await res.json()) as typeof body;
  } catch {
    /* ignore */
  }

  if (res.status === 403 || body.error === "unconfirmed") {
    throw new Error("EmailNotConfirmed");
  }
  if (res.status === 429 || body.error === "rate_limited") {
    throw new Error("RateLimited");
  }
  if (res.status === 503 || body.error === "unavailable") {
    throw new Error("Unavailable");
  }
  if (!res.ok || !body.access_token || !body.refresh_token) {
    throw new Error("InvalidCredentials");
  }

  return {
    id: email,
    email,
    accessToken: body.access_token,
    refreshToken: body.refresh_token,
    idToken: body.id_token,
    expiresIn: body.expires_in ?? 3600,
  };
}

export const authOptions: NextAuthOptions = {
  providers: [
    CredentialsProvider({
      id: "credentials",
      name: "Email",
      credentials: {
        email: { label: "Email", type: "email" },
        password: { label: "Password", type: "password" },
      },
      async authorize(credentials) {
        const email = credentials?.email?.trim().toLowerCase() ?? "";
        const password = credentials?.password ?? "";
        if (!email || !password) {
          return null;
        }
        try {
          return await identityPasswordLogin(email, password);
        } catch (err) {
          const msg = err instanceof Error ? err.message : "InvalidCredentials";
          // NextAuth surfaces thrown Error.message as result.error when redirect:false.
          throw new Error(msg);
        }
      },
    }),
    CognitoProvider({
      id: "cognito",
      clientId: cognitoClientId,
      clientSecret: process.env.COGNITO_CLIENT_SECRET ?? "",
      issuer: cognitoIssuer,
      checks: ["pkce", "state"],
      client: {
        token_endpoint_auth_method: "none",
      },
    }),
  ],
  session: {
    strategy: "jwt",
  },
  pages: {
    signIn: "/login",
  },
  callbacks: {
    async jwt({ token, account, user }) {
      // Custom UI password login (Credentials → Identity → Cognito)
      if (user?.accessToken) {
        applyTokens(
          token,
          user.accessToken,
          user.refreshToken,
          user.expiresIn ?? 3600,
        );
        await enrichFromIdentity(token, true);
        return token;
      }

      // Hosted UI / OIDC sign-in (Google through Cognito)
      if (account) {
        token.accessToken = account.access_token;
        token.refreshToken = account.refresh_token;
        token.error = undefined;
        // One app session per sign-in, like the password sign-in.
        token.sid = newSessionId();
        token.sessionCheckedAt = Date.now();
        if (account.access_token) await registerSession(account.access_token, token.sid);
        if (account.expires_at) {
          token.accessTokenExpires = account.expires_at * 1000;
        } else if (account.expires_in) {
          token.accessTokenExpires =
            Date.now() + Number(account.expires_in) * 1000;
        }
        await enrichFromIdentity(token, true);
        return token;
      }

      // Revoked from another device → end this session now.
      if (await checkRevoked(token)) {
        token.accessToken = undefined;
        token.refreshToken = undefined;
        token.accessTokenExpires = undefined;
        token.error = "SessionRevoked";
        return token;
      }

      // Still valid (60s skew)
      if (
        token.accessToken &&
        token.accessTokenExpires &&
        Date.now() < token.accessTokenExpires - 60_000
      ) {
        await enrichFromIdentity(token, false);
        return token;
      }

      // Refresh
      if (token.refreshToken && cognitoIssuer && cognitoClientId) {
        try {
          const refreshed = await refreshAccessToken({
            issuer: cognitoIssuer,
            clientId: cognitoClientId,
            refreshToken: token.refreshToken,
          });
          token.accessToken = refreshed.access_token;
          token.accessTokenExpires =
            Date.now() + refreshed.expires_in * 1000;
          if (refreshed.refresh_token) {
            token.refreshToken = refreshed.refresh_token;
          }
          token.error = undefined;
          await enrichFromIdentity(token, true);
          return token;
        } catch (err) {
          if (!refreshRejected(err)) {
            // Transient: keep the refresh token and try again on the next request.
            token.error = "RefreshRetry";
            return token;
          }
          token.accessToken = undefined;
          token.refreshToken = undefined;
          token.accessTokenExpires = undefined;
          token.error = "RefreshAccessTokenError";
          return token;
        }
      }

      token.accessToken = undefined;
      token.error = "AccessTokenExpired";
      return token;
    },
    async session({ session, token }) {
      // Never expose refreshToken to the client session.
      session.accessToken = token.accessToken;
      session.error = token.error;
      session.onboardingCompleted = token.onboardingCompleted;
      session.userId = token.userId;
      session.handle = token.handle;
      session.sessionHash = token.sid ? sessionHash(token.sid) : undefined;
      return session;
    },
    async redirect({ url, baseUrl }) {
      if (url.startsWith("/")) {
        return `${baseUrl}${url}`;
      }
      try {
        const u = new URL(url);
        if (u.origin === baseUrl) {
          return url;
        }
      } catch {
        /* fall through */
      }
      return baseUrl;
    },
  },
  secret: process.env.NEXTAUTH_SECRET,
};
