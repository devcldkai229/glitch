"use client";

import { signIn } from "next-auth/react";

/**
 * Cognito Hosted UI step-up: force interactive login so auth_time refreshes.
 * Used when Community returns 403 on ownership accept / delete (re-auth window).
 */
export async function reauthForSensitiveAction(callbackUrl?: string) {
  const url =
    callbackUrl ??
    (typeof window !== "undefined"
      ? `${window.location.pathname}${window.location.search}`
      : "/app");
  // Third arg = OIDC authorizationParams (Cognito honors prompt=login).
  await signIn("cognito", { callbackUrl: url }, { prompt: "login" });
}
