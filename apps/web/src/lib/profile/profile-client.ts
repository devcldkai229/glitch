import type { IdentityClient } from "@/lib/api/identity-client";
import { fakeIdentityClient } from "@/lib/api/fake-identity-client";
import { liveIdentityClient } from "@/lib/api/identity";

/**
 * Profile uses mock by default. Set NEXT_PUBLIC_IDENTITY_PROFILE_MODE=live
 * only when intentionally wiring real Identity (out of scope for this task).
 */
export function getProfileIdentityClient(): IdentityClient {
  const mode = process.env.NEXT_PUBLIC_IDENTITY_PROFILE_MODE ?? "mock";
  if (mode === "live") return liveIdentityClient;
  return fakeIdentityClient;
}

/** Demo token — fake client ignores it; live mode needs a real session token. */
export const PROFILE_MOCK_TOKEN = "mock-profile-token";
