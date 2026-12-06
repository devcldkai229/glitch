"use client";

import { signOut, useSession } from "next-auth/react";
import { useEffect } from "react";

const ENDED = new Set(["SessionRevoked", "RefreshAccessTokenError", "AccessTokenExpired"]);

/** Sends the user to sign-in when the server ended the session (revoked elsewhere, refresh failed). */
export function SessionGuard() {
  const { data } = useSession();
  const error = data?.error;
  useEffect(() => {
    if (error && ENDED.has(error)) void signOut({ callbackUrl: "/login" });
  }, [error]);
  return null;
}
