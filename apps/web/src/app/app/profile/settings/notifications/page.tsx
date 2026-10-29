"use client";

import { NotificationsPanel } from "@/components/profile/settings/notifications-panel";
import { SettingsLayout } from "@/components/profile/settings/settings-layout";

export default function NotificationsSettingsPage() {
  return (
    <SettingsLayout title="Notifications">
      <NotificationsPanel />
    </SettingsLayout>
  );
}
