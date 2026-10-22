import type { NextAuthOptions } from "next-auth";
import CognitoProvider from "next-auth/providers/cognito";

declare module "next-auth" {
  interface Session {
    accessToken?: string;
    error?: string;
  }
}

declare module "next-auth/jwt" {
  interface JWT {
    accessToken?: string;
    accessTokenExpires?: number;
    refreshToken?: string;
    error?: string;
  }
}

const cognitoClientId = process.env.COGNITO_CLIENT_ID ?? "";
const cognitoIssuer = process.env.COGNITO_ISSUER ?? "";

export const authOptions: NextAuthOptions = {
  providers: [
    CognitoProvider({
      id: "cognito",
      clientId: cognitoClientId,
      // Public app client (generate_secret=false): PKCE, no client secret.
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
      if (account) {
        token.accessToken = account.access_token;
        token.refreshToken = account.refresh_token;
        // expires_at is seconds since epoch when present
        if (account.expires_at) {
          token.accessTokenExpires = account.expires_at * 1000;
        } else if (account.expires_in) {
          token.accessTokenExpires =
            Date.now() + Number(account.expires_in) * 1000;
        }
        return token;
      }
      if (
        token.accessTokenExpires &&
        Date.now() < token.accessTokenExpires - 60_000
      ) {
        return token;
      }
      // Expired: clear access token so API calls fail closed (re-login via Hosted UI).
      if (token.accessTokenExpires && Date.now() >= token.accessTokenExpires) {
        token.accessToken = undefined;
        token.error = "AccessTokenExpired";
      }
      return token;
    },
    async session({ session, token }) {
      session.accessToken = token.accessToken;
      session.error = token.error;
      return session;
    },
  },
  secret: process.env.NEXTAUTH_SECRET,
};
