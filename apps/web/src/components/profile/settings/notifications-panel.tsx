"use client";

import { NotificationPreferencesPanel } from "@/components/notification/notification-preferences-panel";

/**
 * Notification-owned scoped preferences (GLOBAL / COMMUNITY / CHANNEL).
 * Identity account notify_* / digest_frequency remain separate privacy/account prefs.
 */
export function NotificationsPanel() {
  return <NotificationPreferencesPanel />;
}
