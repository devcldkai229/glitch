import { SERVICES } from "./config.ts";

const SEGMENT = /^[A-Za-z0-9_.-]{1,128}$/;

/** The /ops/v1 URL of a service, or null when the request names anything else. */
export function opsUrl(service: string, path: string[], search: string): string | null {
  const up = Object.hasOwn(SERVICES, service) ? SERVICES[service] : undefined;
  if (!up?.ops || path.length === 0 || path.length > 8) return null;
  if (path.some((s) => !SEGMENT.test(s) || /^\.+$/.test(s))) return null;
  return `${up.url}/ops/v1/${path.join("/")}${search}`;
}

/** A write must come from a page of this origin and carry the custom header. */
export function sameOrigin(h: Headers): boolean {
  const origin = h.get("origin");
  const host = h.get("host");
  if (!origin || !host || h.get("x-ops-request") !== "1") return false;
  const site = h.get("sec-fetch-site");
  if (site && site !== "same-origin") return false;
  try {
    return new URL(origin).host === host;
  } catch {
    return false;
  }
}

/** The session cookie is `<handle>.<unix expiry>`, HttpOnly: page scripts never see it. */
export function parseSession(v: string | undefined): { handle: string; expiresAt: number } | null {
  const m = /^([A-Za-z0-9_-]{20,200})\.(\d{10})$/.exec(v ?? "");
  if (!m) return null;
  const expiresAt = Number(m[2]);
  return expiresAt * 1000 > Date.now() ? { handle: m[1], expiresAt } : null;
}
