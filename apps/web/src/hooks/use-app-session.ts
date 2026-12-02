"use client";

import { useContext } from "react";
import { SessionContext, type SessionContextValue } from "next-auth/react";

const LOADING: SessionContextValue = { data: null, status: "loading", update: async () => null };

/**
 * useSession() that never throws. next-auth v4 throws in development when no
 * <SessionProvider> is above the caller, and Next 16 renders each page apart
 * from the root layout to validate instant navigation; the page then fell back
 * to client rendering. Without a provider this reports "loading", which every
 * caller already handles.
 */
export function useAppSession(): SessionContextValue {
  return useContext(SessionContext) ?? LOADING;
}
