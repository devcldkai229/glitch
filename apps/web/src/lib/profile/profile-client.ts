import type { IdentityClient } from "@/lib/api/identity-client";
import { liveIdentityClient } from "@/lib/api/identity";

/** Identity client for profile screens (live only; needs the session access token). */
export function getProfileIdentityClient(): IdentityClient {
  return liveIdentityClient;
}
