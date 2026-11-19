"use client";

import { AppShell } from "@/components/app-shell/app-shell";
import { LivePreferencesPanel } from "@/components/notification/live-preferences-panel";
import { getHomeDataset } from "@/data/home/home-fixtures";

/**
 * Notification Service preferences (#8–#10), outside the Identity profile.
 * Also linked from `/app/profile/settings/notifications` when session exists.
 */
export default function NotificationSettingsPage() {
  const dataset = getHomeDataset("returning");
  return (
    <AppShell dataset={dataset} title="Notification settings">
      <div className="mx-auto w-full max-w-3xl overflow-y-auto px-4 py-6 sm:px-6">
        <LivePreferencesPanel />
      </div>
    </AppShell>
  );
}
