/**
 * Browser-facing session shape. The browser never receives the Cognito access
 * token (refresh tokens never reach the session at all); BFF routes read it
 * server-side with getServerSession. Leaf module for node --test.
 */

/** Fields of the NextAuth session JSON that must not reach browser JS. */
const SERVER_ONLY = ["accessToken", "idToken", "refreshToken"] as const;

/** Removes server-only fields from a /api/auth/session JSON body. */
export function stripBrowserSession(json: string): string {
  let body: unknown;
  try {
    body = JSON.parse(json);
  } catch {
    return json;
  }
  if (!body || typeof body !== "object") return json;
  const out = { ...(body as Record<string, unknown>) };
  for (const k of SERVER_ONLY) delete out[k];
  return JSON.stringify(out);
}

/**
 * Value passed where legacy client helpers still take a "token" argument.
 * It is not a credential: those helpers call the same-origin BFF, which
 * ignores any browser Authorization header and uses the server session.
 */
export const BFF_SESSION = "bff-session";

/** BFF_SESSION when useSession() returned a session (authenticated), otherwise undefined. */
export function sessionCredential(session: unknown): string | undefined {
  return session ? BFF_SESSION : undefined;
}
