/**
 * App session helpers (SESSIONS.md): an opaque per-sign-in id lives only in
 * the encrypted NextAuth JWT; Identity stores SHA-256 of it. Device labels
 * are coarse ("Chrome on Windows") — never the raw user agent.
 * Leaf module (node:crypto only) so node --test runs it directly.
 */
import { createHash, randomBytes } from "node:crypto";

export function newSessionId(): string {
  return randomBytes(32).toString("base64url");
}

export function sessionHash(sid: string): string {
  return createHash("sha256").update(sid).digest("hex");
}

export function deviceLabel(ua: string | null | undefined): string {
  const u = ua ?? "";
  // The GLITCH mobile app sends "GLITCH-Mobile/<version> (Android …)".
  const browser = /^GLITCH-Mobile\//.test(u)
    ? "GLITCH app"
    : /Edg\//.test(u)
    ? "Edge"
    : /OPR\/|Opera/.test(u)
      ? "Opera"
      : /Firefox\//.test(u)
        ? "Firefox"
        : /Chrome\//.test(u)
          ? "Chrome"
          : /Safari\//.test(u)
            ? "Safari"
            : "Browser";
  const os = /Windows/.test(u)
    ? "Windows"
    : /iPhone|iPad|iPod/.test(u)
      ? "iOS"
      : /Android/.test(u)
        ? "Android"
        : /Mac OS X|Macintosh/.test(u)
          ? "macOS"
          : /Linux/.test(u)
            ? "Linux"
            : "";
  return os ? `${browser} on ${os}` : browser;
}
