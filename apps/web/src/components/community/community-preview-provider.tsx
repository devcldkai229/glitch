"use client";

/**
 * Thin provider documenting CE01 local-state behavior.
 * State lives in `useCommunityPreviewStore` so /invite and /app routes share SPA memory.
 * Full page refresh resets fixtures — intentional for this prototype.
 */

import type { ReactNode } from "react";

export function CommunityPreviewProvider({ children }: { children: ReactNode }) {
  return children;
}
