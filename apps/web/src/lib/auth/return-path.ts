/**
 * A post-sign-in return path is accepted only when it is a same-origin
 * relative path (no scheme, no protocol-relative `//host`, no backslash
 * tricks), so ?callbackUrl= cannot become an open redirect.
 * Leaf module for node --test.
 */
export function safeReturnPath(raw: string | null | undefined): string | null {
  if (!raw || raw.length > 512) return null;
  if (!raw.startsWith("/") || raw.startsWith("//") || raw.includes("\\")) return null;
  if (/[\u0000-\u001f]/.test(raw)) return null;
  try {
    const u = new URL(raw, "http://glitch.invalid");
    if (u.origin !== "http://glitch.invalid") return null;
    return `${u.pathname}${u.search}${u.hash}`;
  } catch {
    return null;
  }
}
