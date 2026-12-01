"use client";

import { useAppSession } from "@/hooks/use-app-session";
import { sessionCredential } from "@/lib/bff/session-shape";

/**
 * Cognito access token from NextAuth session for Community Traefik calls.
 * Undefined while loading or unauthenticated.
 */
export function useCommunityAccessToken(): {
  accessToken: string | undefined;
  status: "loading" | "authenticated" | "unauthenticated";
} {
  const { data, status } = useAppSession();
  return {
    accessToken: sessionCredential(data),
    status,
  };
}

export function newIdempotencyKey(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  return `idem-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}
