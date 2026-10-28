/**
 * Server-side Community base URL for Next.js BFF.
 * Browser uses NEXT_PUBLIC_API_URL + /community prefix (Traefik strip).
 * Prefer COMMUNITY_INTERNAL_URL=http://127.0.0.1:8082 for Node on Windows.
 */

export type CommunityUrlMode = "traefik" | "direct";

export function resolveCommunityApi(): {
  base: string;
  mode: CommunityUrlMode;
} {
  const internal = (process.env.COMMUNITY_INTERNAL_URL ?? "").replace(/\/$/, "");
  if (internal) {
    return { base: internal, mode: "direct" };
  }
  const publicBase = (
    process.env.NEXT_PUBLIC_API_URL || "http://api.localhost"
  ).replace(/\/$/, "");
  return { base: publicBase, mode: "traefik" };
}

/** Path on Community service after Traefik strip, e.g. `/v1/communities/x`. */
export function communityUrl(servicePath: string): string {
  const path = servicePath.startsWith("/") ? servicePath : `/${servicePath}`;
  const { base, mode } = resolveCommunityApi();
  if (mode === "direct") {
    return `${base}${path}`;
  }
  return `${base}/community${path}`;
}
