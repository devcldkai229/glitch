"use client";

import type { ReactNode } from "react";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { SettingsSideNav } from "@/components/profile/profile-nav";
import { ProfileShell } from "@/components/profile/profile-shell";
import { Button } from "@/components/ui/button";
import { useT } from "@/i18n/provider";
import { useProfileStore } from "@/stores/profile-store";

export function SettingsLayout({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  const pathname = usePathname();
  const commitPreferences = useProfileStore((s) => s.commitPreferences);
  const discardDraft = useProfileStore((s) => s.discardDraft);
  const saving = useProfileStore((s) => s.saving);
  const dirty = useProfileStore(
    (s) => JSON.stringify(s.baseline) !== JSON.stringify(s.draft),
  );
  const [error, setError] = useState<string | null>(null);
  const t = useT();

  // Notification settings use notification-preview-store (not Identity draft).
  const prefsPages = pathname.includes("/settings/privacy");

  async function onSave() {
    if (!prefsPages) {
      // Blocks, sessions and account save through their own calls
      discardDraft();
      return;
    }
    setError(null);
    try {
      await commitPreferences();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("common.saveFailed"));
    }
  }

  return (
    <ProfileShell title={title}>
      <div className="grid gap-6 pb-10 lg:grid-cols-[12rem_minmax(0,1fr)]">
        <SettingsSideNav />
        <div className="min-w-0 space-y-4">
          {children}
          {prefsPages ? (
            <div className="flex flex-wrap gap-2 border-t border-glitch-border pt-4">
              {error ? (
                <p className="w-full text-sm text-destructive" role="alert">
                  {error}
                </p>
              ) : null}
              <Button
                type="button"
                disabled={!dirty || saving}
                onClick={() => void onSave()}
              >
                {saving ? t("common.saving") : t("common.saveChanges")}
              </Button>
              <Button
                type="button"
                variant="outline"
                disabled={!dirty || saving}
                onClick={() => discardDraft()}
              >
                {t("common.cancel")}
              </Button>
            </div>
          ) : null}
        </div>
      </div>
    </ProfileShell>
  );
}
