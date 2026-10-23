import type { NextAuthOptions, User } from "next-auth";
import CredentialsProvider from "next-auth/providers/credentials";
import CognitoProvider from "next-auth/providers/cognito";

import {
  fetchMeSnapshot,
  refreshAccessToken,
} from "@/lib/cognito-token";

declare module "next-auth" {
  interface Session {
    accessToken?: string;
    error?: string;
    onboardingCompleted?: boolean;
    userId?: string;
    handle?: string;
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
  }
}

const cognitoClientId = process.env.COGNITO_CLIENT_ID ?? "";
const cognitoIssuer = process.env.COGNITO_ISSUER ?? "";
const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://api.localhost";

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

  const me = await fetchMeSnapshot(apiBase, token.accessToken);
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
  const res = await fetch(`${apiBase}/identity/auth/login`, {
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

      // Hosted UI / OIDC sign-in
      if (account) {
        token.accessToken = account.access_token;
        token.refreshToken = account.refresh_token;
        token.error = undefined;
        if (account.expires_at) {
          token.accessTokenExpires = account.expires_at * 1000;
        } else if (account.expires_in) {
          token.accessTokenExpires =
            Date.now() + Number(account.expires_in) * 1000;
        }
        await enrichFromIdentity(token, true);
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
        } catch {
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
