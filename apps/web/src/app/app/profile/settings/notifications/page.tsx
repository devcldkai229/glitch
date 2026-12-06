"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

/**
 * Notification preferences are owned by the Notification service; this
 * profile-settings entry forwards to that page.
 */
export default function NotificationsSettingsPage() {
  const router = useRouter();
  useEffect(() => {
    router.replace("/app/notifications/settings");
  }, [router]);
  return (
    <p className="p-6 text-sm text-glitch-muted">Opening notification settings…</p>
  );
}
