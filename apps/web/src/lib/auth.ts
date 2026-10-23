import type { NextAuthOptions } from "next-auth";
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

async function enrichFromIdentity(
  token: {
    accessToken?: string;
    onboardingCompleted?: boolean;
    userId?: string;
    handle?: string;
    profileFetchedAt?: number;
  },
  force = false,
) {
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

export const authOptions: NextAuthOptions = {
  providers: [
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
    async jwt({ token, account }) {
      // Initial Hosted UI sign-in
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
      // Allow relative callback URLs; keep same-origin absolute.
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
