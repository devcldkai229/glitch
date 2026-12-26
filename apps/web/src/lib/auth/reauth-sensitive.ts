"use client";

import { safeReturnPath } from "./return-path.ts";

/**
 * Step-up: send the user through an interactive sign-in so the new access
 * token carries a fresh auth_time (Identity sets it at password or Google
 * sign-in; refreshes keep the original). Used when Community returns 403 on
 * ownership accept / delete (re-auth window). After a password sign-in the
 * login form returns to callbackUrl.
 */
export async function reauthForSensitiveAction(callbackUrl?: string) {
  const here =
    typeof window !== "undefined" ? `${window.location.pathname}${window.location.search}` : "/app";
  const back = safeReturnPath(callbackUrl ?? here) ?? "/app";
  // Full load on purpose: the sign-in replaces the session cookie.
  // eslint-disable-next-line @next/next/no-location-assign-relative-destination
  window.location.assign(`/login?error=reauth&callbackUrl=${encodeURIComponent(back)}`);
}
