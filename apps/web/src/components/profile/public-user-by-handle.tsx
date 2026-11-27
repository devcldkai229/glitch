"use client";

import { AppShell } from "@/components/app-shell/app-shell";
import { UserProfileCard } from "@/components/profile/user-profile-card";

/** /app/u/[handle]: the same profile card as the in-app dialog, as a page. */
export function PublicUserByHandle({ handle }: { handle: string }) {
  return (
    <AppShell title={`@${handle}`}>
      <div className="mx-auto w-full max-w-4xl px-4 py-8 sm:px-6">
        <div className="overflow-hidden rounded-2xl bg-glitch-surface ring-1 ring-glitch-border/70">
          <UserProfileCard handle={handle} />
        </div>
      </div>
    </AppShell>
  );
}
