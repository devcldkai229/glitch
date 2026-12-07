/**
 * Pure helpers of the Lens GitHub connect flow (AI-9). Leaf module (no
 * imports) so node --test runs it directly.
 */

/** sessionStorage key holding the channel path to come back to after GitHub. */
export const RETURN_KEY = "glitch.lens.return";

/**
 * The browser is only ever sent to github.com for authorization or App
 * installation: a compromised or misconfigured upstream cannot turn the
 * connect button into an open redirect.
 */
export function isGithubUrl(raw: string): boolean {
  let u: URL;
  try {
    u = new URL(raw);
  } catch {
    return false;
  }
  return u.protocol === "https:" && u.hostname === "github.com" && u.port === "" && !u.username && !u.password;
}

/** Only same-app channel paths are valid return targets. */
export function safeReturnPath(raw: string | null | undefined): string | null {
  if (!raw || raw.length > 300) return null;
  if (!raw.startsWith("/app/") || raw.startsWith("//") || raw.includes("\\") || raw.includes("..")) return null;
  return /^\/app\/[A-Za-z0-9/_-]+$/.test(raw) ? raw : null;
}

export type PickFragment = { pick: string; channel: string } | { error: string } | null;

const TOKEN_RE = /^[A-Za-z0-9_-]{20,128}$/;
const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Reads `#pick=…&channel=…` or `#error=…` written by the BFF callback. */
export function parsePickFragment(hash: string): PickFragment {
  const p = new URLSearchParams(hash.startsWith("#") ? hash.slice(1) : hash);
  const error = p.get("error");
  if (error) return { error: /^[a-z_]{1,40}$/.test(error) ? error : "unavailable" };
  const pick = p.get("pick") ?? "";
  const channel = p.get("channel") ?? "";
  if (TOKEN_RE.test(pick) && UUID_RE.test(channel)) return { pick, channel };
  return null;
}

/** Comma or newline separated globs → at most 10 trimmed entries. */
export function parseGlobs(raw: string): string[] {
  return raw
    .split(/[\n,]/)
    .map((g) => g.trim())
    .filter(Boolean)
    .slice(0, 10);
}
