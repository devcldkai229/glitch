/**
 * PKCE helpers for the Google sign-in (RFC 7636, contracts/mobile-session.md).
 * Pure: the caller passes random bytes and a SHA-256 digest, so node --test
 * covers the encoding without native modules.
 */
const ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";

/** base64url without padding. */
export function base64Url(bytes: Uint8Array): string {
  let out = "";
  let i = 0;
  for (; i + 2 < bytes.length; i += 3) {
    const n = (bytes[i]! << 16) | (bytes[i + 1]! << 8) | bytes[i + 2]!;
    out += ALPHABET[(n >> 18) & 63]! + ALPHABET[(n >> 12) & 63]! + ALPHABET[(n >> 6) & 63]! + ALPHABET[n & 63]!;
  }
  const rest = bytes.length - i;
  if (rest === 1) {
    const n = bytes[i]! << 16;
    out += ALPHABET[(n >> 18) & 63]! + ALPHABET[(n >> 12) & 63]!;
  } else if (rest === 2) {
    const n = (bytes[i]! << 16) | (bytes[i + 1]! << 8);
    out += ALPHABET[(n >> 18) & 63]! + ALPHABET[(n >> 12) & 63]! + ALPHABET[(n >> 6) & 63]!;
  }
  return out;
}

/** A verifier from 32 random bytes: 43 base64url characters. */
export function verifierFrom(random: Uint8Array): string {
  if (random.length < 32) throw new Error("pkce: need at least 32 random bytes");
  return base64Url(random.subarray(0, 32));
}

/** Reads `code` or `error` from the glitch://auth return URL. */
export function parseAuthReturn(url: string): { code: string } | { error: string } {
  const q = url.includes("?") ? url.slice(url.indexOf("?") + 1) : "";
  const params = new URLSearchParams(q.split("#")[0]);
  const code = params.get("code");
  if (code && /^[A-Za-z0-9_-]{43}$/.test(code)) return { code };
  const error = params.get("error");
  return { error: error && /^[a-z_]{1,32}$/.test(error) ? error : "oauth_failed" };
}
