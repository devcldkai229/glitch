import type { IdentityClient } from "@/lib/api/identity-client";
import { fakeIdentityClient } from "@/lib/api/fake-identity-client";
import { liveIdentityClient } from "@/lib/api/identity";

/**
 * Profile Identity client. Default `live` (real session token required).
 * Set NEXT_PUBLIC_IDENTITY_PROFILE_MODE=mock for offline UI without Cognito.
 */
export function isProfileLive(): boolean {
  return (process.env.NEXT_PUBLIC_IDENTITY_PROFILE_MODE ?? "live") === "live";
}

export function getProfileIdentityClient(): IdentityClient {
  if (isProfileLive()) return liveIdentityClient;
  return fakeIdentityClient;
}

/** Used only when profile mode is mock. Live mode requires session accessToken. */
export const PROFILE_MOCK_TOKEN = "mock-profile-token";
