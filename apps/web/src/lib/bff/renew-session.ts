/**
 * Renews the session cookie through /api/auth/session, the only route where
 * NextAuth can write it (and so the only place the access token is refreshed;
 * see bffAuthOptions in lib/auth.ts). Single-flight: many 401s at once share
 * one call. Resolves true when the session is still signed in.
 */
let inflight: Promise<boolean> | null = null;

export function renewSession(): Promise<boolean> {
  if (typeof window === "undefined") return Promise.resolve(false);
  inflight ??= (async () => {
    try {
      const res = await fetch("/api/auth/session", { cache: "no-store", credentials: "same-origin" });
      if (!res.ok) return false;
      const s = (await res.json()) as { userId?: string; error?: string } | null;
      return Boolean(s?.userId) && !s?.error;
    } catch {
      return false;
    } finally {
      // Let the next expiry trigger a new renewal.
      setTimeout(() => {
        inflight = null;
      }, 0);
    }
  })();
  return inflight;
}
