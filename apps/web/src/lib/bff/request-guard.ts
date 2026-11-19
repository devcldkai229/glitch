/**
 * Guards for state-changing BFF requests. Leaf module (node --test).
 *
 * The session cookie is SameSite=Lax, which blocks cross-site POSTs but not
 * same-site cross-origin ones (a sibling subdomain, another *.localhost app).
 * A write must therefore come from our own origin: the browser's Origin
 * header, or Sec-Fetch-Site when Origin is absent.
 */

const SAFE = new Set(["GET", "HEAD", "OPTIONS"]);

/** null when allowed, otherwise the reason (403). */
export function checkSameOrigin(method: string, headers: Headers, appOrigin: string | null): string | null {
  if (SAFE.has(method.toUpperCase())) return null;
  const origin = headers.get("origin");
  if (origin) {
    if (appOrigin && origin === appOrigin) return null;
    if (!appOrigin && headers.get("sec-fetch-site") === "same-origin") return null;
    return "cross-origin request";
  }
  const site = headers.get("sec-fetch-site");
  if (site === "same-origin" || site === "none") return null;
  // No Origin and no fetch metadata: not a browser (curl, server). The
  // session cookie is still required, so this is not a CSRF vector.
  if (site === null) return null;
  return "cross-site request";
}

/** The app origin from NEXTAUTH_URL (e.g. http://localhost:3000), or null. */
export function appOriginFrom(nextauthUrl: string | undefined): string | null {
  if (!nextauthUrl) return null;
  try {
    return new URL(nextauthUrl).origin;
  } catch {
    return null;
  }
}

export class BodyTooLarge extends Error {}

/**
 * Reads at most maxBytes of a request body (Content-Length checked first,
 * then counted while streaming), so a huge upload cannot exhaust memory.
 */
export async function readBoundedBody(req: Request, maxBytes: number): Promise<string | undefined> {
  const declared = Number(req.headers.get("content-length") ?? "");
  if (Number.isFinite(declared) && declared > maxBytes) throw new BodyTooLarge();
  if (!req.body) return undefined;
  const reader = req.body.getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    total += value.byteLength;
    if (total > maxBytes) {
      await reader.cancel();
      throw new BodyTooLarge();
    }
    chunks.push(value);
  }
  if (total === 0) return undefined;
  const buf = new Uint8Array(total);
  let off = 0;
  for (const c of chunks) {
    buf.set(c, off);
    off += c.byteLength;
  }
  return new TextDecoder().decode(buf);
}
