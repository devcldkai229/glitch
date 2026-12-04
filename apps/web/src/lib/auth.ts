import type { NextAuthOptions, User } from "next-auth";
import CredentialsProvider from "next-auth/providers/credentials";

import {
  fetchMeSnapshot,
  refreshAccessToken,
  refreshRejected,
} from "@/lib/auth-token";
import { identityUrl } from "@/lib/identity-url";
import { sessionHash } from "@/lib/session-device";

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

/**
 * Refresh this long before the access token (15 min) expires. Larger than the
 * SessionProvider refetchInterval (5 min) so an open tab always refreshes
 * through /api/auth/session, the one place that can write the cookie.
 */
const REFRESH_AHEAD_MS = 6 * 60_000;
/** Route handlers treat a token this close to expiry as expired. */
const READ_SKEW_MS = 30_000;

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
    expiresIn: body.expires_in ?? 900,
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
  ],
  session: {
    strategy: "jwt",
  },
  pages: {
    signIn: "/login",
  },
  callbacks: {
    async jwt({ token, user }) {
      // Credentials provider (Identity /auth/login); the custom UI uses
      // /api/auth/password-login and Google uses /api/auth/oauth/*.
      if (user?.accessToken) {
        applyTokens(
          token,
          user.accessToken,
          user.refreshToken,
          user.expiresIn ?? 900,
        );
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

      // Still valid. Refresh early (REFRESH_AHEAD_MS > the SessionProvider
      // poll) so the 5-minute session poll renews the cookie before route
      // handlers, which cannot write it, ever see an expired token.
      if (
        token.accessToken &&
        token.accessTokenExpires &&
        Date.now() < token.accessTokenExpires - REFRESH_AHEAD_MS
      ) {
        await enrichFromIdentity(token, false);
        return token;
      }

      // Refresh
      if (token.refreshToken) {
        try {
          const refreshed = await refreshAccessToken(token.refreshToken);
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

/**
 * For getServerSession in route handlers. next-auth 4 cannot write the
 * session cookie there (its setCookie is a no-op), so a refresh in that path
 * would rotate the refresh token at Identity and throw the new one away: the
 * next request would present the old token and Identity would revoke the
 * whole family as a reuse. This variant never refreshes and never calls
 * Identity: an expiring token reads as signed out (401), and the browser
 * renews the cookie through /api/auth/session and retries (lib/bff/client.ts).
 */
export const bffAuthOptions: NextAuthOptions = {
  ...authOptions,
  callbacks: {
    ...authOptions.callbacks,
    async jwt({ token }) {
      if (!token.accessToken || !token.accessTokenExpires || Date.now() >= token.accessTokenExpires - READ_SKEW_MS) {
        token.accessToken = undefined;
        token.error = token.error ?? "RefreshRequired";
      }
      return token;
    },
  },
};
