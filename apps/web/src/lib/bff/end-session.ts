import { revokeRefreshToken } from "@/lib/auth-token";
import { identityUrl } from "@/lib/identity-url";
import { sessionHash } from "@/lib/session-device";

/**
 * Ends one app session at Identity (web logout and mobile logout share it):
 * marks this device signed out in the account's session list and revokes
 * the refresh-token family. Best effort: a failure never keeps the caller
 * signed in on this device.
 */
export async function endIdentitySession(token: { accessToken?: unknown; refreshToken?: unknown; sid?: unknown } | null) {
  if (!token) return;
  if (typeof token.accessToken === "string" && typeof token.sid === "string") {
    try {
      await fetch(identityUrl("/me/sessions/current"), {
        method: "DELETE",
        headers: { Authorization: `Bearer ${token.accessToken}`, "X-Glitch-Session-Hash": sessionHash(token.sid) },
        signal: AbortSignal.timeout(3_000),
      });
    } catch {
      // Best effort.
    }
  }
  if (typeof token.refreshToken === "string" && token.refreshToken) {
    try {
      await revokeRefreshToken(token.refreshToken);
    } catch {
      // Best effort.
    }
  }
}
