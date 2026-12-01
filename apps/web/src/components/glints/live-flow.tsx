"use client";

import { Suspense } from "react";

import { LiveDiscovery } from "@/components/live/discover/live-discovery";

/**
 * The Flow's Live tab (GL-ADR-044): Live Discovery, so the viewer explores
 * what is live (featured, categories, sections) before joining one; a card
 * opens the full watch page. No room is joined from here and at most one
 * muted preview plays.
 */
export function LiveFlow() {
  return (
    <div className="flex min-h-0 flex-1" data-testid="glints-live-discovery">
      <Suspense fallback={null}>
        <LiveDiscovery embedded />
      </Suspense>
    </div>
  );
}
