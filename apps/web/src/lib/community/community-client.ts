import type { CommunityClient } from "@/lib/api/community-client";
import { liveCommunityClient } from "@/lib/api/community";
import { fakeCommunityClient } from "@/lib/api/fake-community-client";
import { isCommunityLive } from "@/lib/community/community-data-source";

/** Live Traefik client when flag is live; otherwise fixture fake. */
export function getCommunityClient(): CommunityClient {
  return isCommunityLive() ? liveCommunityClient : fakeCommunityClient;
}
