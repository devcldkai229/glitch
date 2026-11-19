"use client";

import Link from "next/link";

import { NotificationCenter } from "@/components/notification/notification-center";
import { PreviewStateSwitcher } from "@/components/realtime/preview-state-switcher";
import { Button } from "@/components/ui/button";
import type { NotificationConnectionState } from "@/data/notification/types";
import { useNotificationPreviewStore } from "@/stores/notification-preview-store";

const CONNECTIONS: NotificationConnectionState[] = [
  "CONNECTED",
  "RECONNECTING",
  "OFFLINE",
];

export function NotificationLab() {
  const connectionState = useNotificationPreviewStore((s) => s.connectionState);
  const setConnectionState = useNotificationPreviewStore(
    (s) => s.setConnectionState,
  );
  const resetFixtures = useNotificationPreviewStore((s) => s.resetFixtures);
  const markAllRead = useNotificationPreviewStore((s) => s.markAllRead);
  const notifications = useNotificationPreviewStore((s) => s.notifications);
  const unread = notifications.filter(
    (n) => n.state !== "CANCELLED" && n.readAt == null,
  ).length;
  const setDetailId = useNotificationPreviewStore((s) => s.setDetailId);

  return (
    <div className="flex min-h-svh flex-col bg-glitch-bg">
      <div className="border-b border-glitch-border/70 px-4 py-3">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center gap-2">
          <p className="mr-auto text-xs text-glitch-muted">
            Notification Lab · local fixtures ·{" "}
            <Link
              href="/app/notifications"
              className="text-glitch-accent underline-offset-2 hover:underline"
            >
              /app/notifications
            </Link>
          </p>
          <PreviewStateSwitcher
            states={CONNECTIONS}
            value={connectionState}
            onChange={setConnectionState}
          />
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-[10px]"
            onClick={() => markAllRead()}
          >
            Zero unread ({unread})
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-[10px]"
            onClick={() => setDetailId("n-restricted")}
          >
            Open restricted
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-7 text-[10px]"
            onClick={() => resetFixtures()}
          >
            Reset
          </Button>
        </div>
      </div>
      <NotificationCenter />
    </div>
  );
}
