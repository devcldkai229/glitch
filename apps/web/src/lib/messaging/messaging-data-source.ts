/**
 * fixture (default) = in-memory CE02 preview.
 * live = BFF → Messaging service. Requires the Community live tree too, since
 * channel ids must be real Community ids for Messaging authz.
 */

import { isCommunityLive } from "@/lib/community/community-data-source";

export function isMessagingLive(): boolean {
  const raw = (process.env.NEXT_PUBLIC_MESSAGING_DATA_SOURCE ?? "fixture").trim().toLowerCase();
  return raw === "live" && isCommunityLive();
}
