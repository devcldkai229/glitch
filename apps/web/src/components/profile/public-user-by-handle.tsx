"use client";

import { AppShell } from "@/components/app-shell/app-shell";
import { UserGlints } from "@/components/glints/profile-glints";
import { UserProfileCard } from "@/components/profile/user-profile-card";

/** /app/u/[handle]: the same profile card as the in-app dialog, as a page. */
export function PublicUserByHandle({ handle }: { handle: string }) {
  return (
    <AppShell title={`@${handle}`}>
      <div className="min-h-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-4xl space-y-8 px-4 py-8 sm:px-6">
        <div className="overflow-hidden rounded-2xl bg-glitch-surface ring-1 ring-glitch-border/70">
          <UserProfileCard handle={handle} />
        </div>
        <div className="mx-auto max-w-2xl">
          <UserGlints handle={handle} />
        </div>
      </div>
      </div>
    </AppShell>
  );
}
