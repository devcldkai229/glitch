"use client";

import { AppShell } from "@/components/app-shell/app-shell";
import { NotificationPreferencesPanel } from "@/components/notification/notification-preferences-panel";
import { getHomeDataset } from "@/data/home/home-fixtures";

/**
 * Notification-owned preferences outside ProfileShell Identity hydrate.
 * Also linked from `/app/profile/settings/notifications` when session exists.
 */
export default function NotificationSettingsPage() {
  const dataset = getHomeDataset("returning");
  return (
    <AppShell dataset={dataset} title="Notification settings">
      <div className="mx-auto w-full max-w-3xl px-4 py-6 sm:px-6">
        <NotificationPreferencesPanel />
      </div>
    </AppShell>
  );
}
