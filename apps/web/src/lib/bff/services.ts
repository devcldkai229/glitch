/**
 * Upstream base URLs for the BFF (server only). Each service prefers a direct
 * `<SVC>_INTERNAL_URL` (Node on Windows often cannot resolve api.localhost);
 * otherwise NEXT_PUBLIC_API_URL + "/<svc>" through Traefik, which strips the
 * prefix. Leaf module (no imports) so node --test can load it.
 */

export type UpstreamService =
  | "identity" | "community" | "messaging" | "subscription" | "notification" | "realtime" | "search" | "media" | "cosmetics"
  | "publishing" | "broadcast" | "commerce" | "interpreter" | "voicememory" | "qa" | "catchup" | "lens" | "moderation";

const INTERNAL_ENV: Record<UpstreamService, string> = {
  identity: "IDENTITY_INTERNAL_URL",
  community: "COMMUNITY_INTERNAL_URL",
  messaging: "MESSAGING_INTERNAL_URL",
  subscription: "SUBSCRIPTION_INTERNAL_URL",
  notification: "NOTIFICATION_INTERNAL_URL",
  realtime: "REALTIME_INTERNAL_URL",
  search: "SEARCH_INTERNAL_URL",
  media: "MEDIA_INTERNAL_URL",
  cosmetics: "COSMETICS_INTERNAL_URL",
  publishing: "PUBLISHING_INTERNAL_URL",
  broadcast: "BROADCAST_INTERNAL_URL",
  commerce: "COMMERCE_INTERNAL_URL",
  interpreter: "INTERPRETER_INTERNAL_URL",
  voicememory: "VOICE_MEMORY_INTERNAL_URL",
  qa: "QA_INTERNAL_URL",
  catchup: "CATCHUP_INTERNAL_URL",
  lens: "LENS_INTERNAL_URL",
  moderation: "MODERATION_INTERNAL_URL",
};

/** Absolute upstream URL for a service path such as `/v1/plans?scope=USER`. */
export function serviceUrl(service: UpstreamService, servicePath: string, env: Record<string, string | undefined> = process.env): string {
  const path = servicePath.startsWith("/") ? servicePath : `/${servicePath}`;
  const internal = (env[INTERNAL_ENV[service]] ?? "").trim().replace(/\/$/, "");
  if (internal) return `${internal}${path}`;
  const publicBase = (env.NEXT_PUBLIC_API_URL || "http://api.localhost").replace(/\/$/, "");
  return `${publicBase}/${service}${path}`;
}
