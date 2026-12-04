"use client";

import { useAppSession } from "@/hooks/use-app-session";
import { sessionCredential } from "@/lib/bff/session-shape";
import { uuidV4 } from "@/lib/payments/idempotency";

/**
 * Identity-issued access token from the NextAuth session for Community Traefik calls.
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

/** A fresh UUID v4 (also outside secure contexts, where randomUUID is missing). */
export function newIdempotencyKey(): string {
  return uuidV4();
}
