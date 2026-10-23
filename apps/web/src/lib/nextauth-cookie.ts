/**
 * NextAuth JWT session cookies — chunk large tokens the same way next-auth does.
 * Cognito access+refresh in one JWT often exceeds ~4KB; a single cookie is dropped
 * by the browser and withAuth then redirects to /login?callbackUrl=...
 */

const CHUNK_SIZE = 3500;

export type SessionCookieOptions = {
  httpOnly: boolean;
  sameSite: "lax" | "strict" | "none";
  path: string;
  secure: boolean;
  maxAge: number;
};

export function sessionCookieName(secure: boolean): string {
  return secure
    ? "__Secure-next-auth.session-token"
    : "next-auth.session-token";
}

/** Split JWT into next-auth.session-token or .0 .1 .2 ... */
export function chunkSessionToken(
  name: string,
  value: string,
): { name: string; value: string }[] {
  if (value.length <= CHUNK_SIZE) {
    return [{ name, value }];
  }
  const chunks: { name: string; value: string }[] = [];
  for (let i = 0; i * CHUNK_SIZE < value.length; i++) {
    chunks.push({
      name: `${name}.${i}`,
      value: value.slice(i * CHUNK_SIZE, (i + 1) * CHUNK_SIZE),
    });
  }
  return chunks;
}

/** Names to clear before setting a new session (base + previous chunks). */
export function sessionCookieNamesToClear(secure: boolean): string[] {
  const base = sessionCookieName(secure);
  const names = [base];
  for (let i = 0; i < 10; i++) {
    names.push(`${base}.${i}`);
  }
  return names;
}
