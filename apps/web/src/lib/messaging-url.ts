/**
 * Server-side Messaging base URL for the Next.js BFF.
 * Prefer MESSAGING_INTERNAL_URL=http://127.0.0.1:8083 (direct); otherwise
 * NEXT_PUBLIC_API_URL + /messaging (Traefik strips the prefix).
 */

export function messagingUrl(servicePath: string): string {
  const path = servicePath.startsWith("/") ? servicePath : `/${servicePath}`;
  const internal = (process.env.MESSAGING_INTERNAL_URL ?? "").replace(/\/$/, "");
  if (internal) return `${internal}${path}`;
  const publicBase = (process.env.NEXT_PUBLIC_API_URL || "http://api.localhost").replace(/\/$/, "");
  return `${publicBase}/messaging${path}`;
}
