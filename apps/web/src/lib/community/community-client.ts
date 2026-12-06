import type { CommunityClient } from "@/lib/api/community-client";
import { liveCommunityClient } from "@/lib/api/community";

/** Community client through Traefik (live only). */
export function getCommunityClient(): CommunityClient {
  return liveCommunityClient;
}
