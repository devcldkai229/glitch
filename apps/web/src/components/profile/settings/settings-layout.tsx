"use client";

import type { ReactNode } from "react";

import { SettingsSideNav } from "@/components/profile/profile-nav";
import { ProfileShell } from "@/components/profile/profile-shell";
import { Button } from "@/components/ui/button";
import { useProfileDemoStore } from "@/stores/profile-demo-store";

export function SettingsLayout({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  const commitDraft = useProfileDemoStore((s) => s.commitDraft);
  const discardDraft = useProfileDemoStore((s) => s.discardDraft);
  const dirty = useProfileDemoStore(
    (s) => JSON.stringify(s.baseline) !== JSON.stringify(s.draft),
  );

  return (
    <ProfileShell title={title}>
      <div className="grid gap-6 pb-10 lg:grid-cols-[12rem_minmax(0,1fr)]">
        <SettingsSideNav />
        <div className="min-w-0 space-y-4">
          {children}
          <div className="flex flex-wrap gap-2 border-t border-glitch-border pt-4">
            <Button
              type="button"
              disabled={!dirty}
              onClick={() => commitDraft()}
            >
              Save changes
            </Button>
            <Button
              type="button"
              variant="outline"
              disabled={!dirty}
              onClick={() => discardDraft()}
            >
              Cancel
            </Button>
          </div>
        </div>
      </div>
    </ProfileShell>
  );
}
