"use client";

import { AppShell } from "@/components/app-shell/app-shell";
import { LiveNotificationCenter } from "@/components/notification/live-notification-center";
import { getHomeDataset } from "@/data/home/home-fixtures";

/** Notification Center on the live Notification Service (through the BFF). */
export default function NotificationsPage() {
  return (
    <AppShell dataset={getHomeDataset("returning")} title="Notifications">
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
        <LiveNotificationCenter />
      </div>
    </AppShell>
  );
}
