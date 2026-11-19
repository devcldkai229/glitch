"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";

/**
 * Profile settings entry redirects to Notification-owned preferences route
 * (avoids Identity hydrate gate for fixture preview).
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
