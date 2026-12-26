/**
 * Server-side Identity base URL for Next.js BFF (password-login, session enrich).
 *
 * Browser uses NEXT_PUBLIC_API_URL=http://api.localhost (Traefik + /identity prefix).
 * Node on Windows often cannot resolve `api.localhost` → ENOTFOUND → "unavailable".
 * Prefer IDENTITY_INTERNAL_URL=http://127.0.0.1:8081 (direct Go service, no /identity strip).
 *
 * Direct mode is required for the BFF-only auth routes (/auth/login,
 * /auth/token/refresh, /auth/logout, /auth/oauth/exchange): Traefik denies
 * them at the edge so per-IP login limits see the real client IP.
 */

export type IdentityUrlMode = "traefik" | "direct";

export function resolveIdentityApi(): {
  base: string;
  mode: IdentityUrlMode;
} {
  const internal = (process.env.IDENTITY_INTERNAL_URL ?? "").replace(/\/$/, "");
  if (internal) {
    return { base: internal, mode: "direct" };
  }
  const publicBase = (
    process.env.NEXT_PUBLIC_API_URL || "http://api.localhost"
  ).replace(/\/$/, "");
  return { base: publicBase, mode: "traefik" };
}

/** Path on Identity service after Traefik strip, e.g. `/auth/login` or `/me`. */
export function identityUrl(servicePath: string): string {
  const path = servicePath.startsWith("/") ? servicePath : `/${servicePath}`;
  const { base, mode } = resolveIdentityApi();
  if (mode === "direct") {
    return `${base}${path}`;
  }
  return `${base}/identity${path}`;
}
