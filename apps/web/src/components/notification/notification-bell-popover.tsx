"use client";

import Link from "next/link";
import { Bell, Settings } from "lucide-react";

import { NotificationRow } from "@/components/notification/notification-row";
import { buttonVariants } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverDescription,
  PopoverTitle,
  PopoverTrigger,
} from "@/components/ui/popover";
import { ScrollArea } from "@/components/ui/scroll-area";
import { cn } from "@/lib/utils";
import { useNotificationPreviewStore } from "@/stores/notification-preview-store";

export function NotificationBellPopover({
  className,
  iconClassName,
  label = "Notifications",
  showLabel,
  side = "right",
}: {
  className?: string;
  iconClassName?: string;
  label?: string;
  showLabel?: boolean;
  side?: "top" | "bottom" | "left" | "right";
}) {
  const notifications = useNotificationPreviewStore((s) => s.notifications);
  const connectionState = useNotificationPreviewStore((s) => s.connectionState);
  const latest = notifications
    .filter((n) => n.state !== "CANCELLED")
    .sort(
      (a, b) =>
        new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
    )
    .slice(0, 5);
  const unreadN = notifications.filter(
    (n) => n.state !== "CANCELLED" && n.readAt == null,
  ).length;
  const unreadBadge =
    unreadN <= 0 ? null : unreadN > 99 ? "99+" : String(unreadN);

  return (
    <Popover>
      <PopoverTrigger
        render={
          <button
            type="button"
            className={cn(
              "relative inline-flex items-center justify-center outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
              className,
            )}
            aria-label={
              unreadBadge
                ? `${label}, ${unreadBadge} unread`
                : label
            }
          />
        }
      >
        <Bell className={cn("size-5", iconClassName)} aria-hidden />
        {showLabel ? (
          <span className="text-[10px]">{label === "Notifications" ? "Alerts" : label}</span>
        ) : null}
        {unreadBadge ? (
          <span className="absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-glitch-accent px-1 text-[9px] font-semibold text-glitch-bg">
            {unreadBadge}
          </span>
        ) : null}
      </PopoverTrigger>
      <PopoverContent
        align="end"
        side={side}
        sideOffset={12}
        className="w-[min(100vw-1.5rem,22rem)] overflow-hidden p-0"
      >
        <div className="flex items-start justify-between gap-2 border-b border-glitch-border/70 px-3 py-2.5">
          <div>
            <PopoverTitle>Stay in the loop</PopoverTitle>
            <PopoverDescription className="mt-0.5">
              Local fixture inbox — not Notification Service
              {connectionState !== "CONNECTED"
                ? ` · ${connectionState}`
                : ""}
            </PopoverDescription>
          </div>
          <Link
            href="/app/notifications/settings"
            className="inline-flex size-8 items-center justify-center rounded-lg text-glitch-muted hover:bg-glitch-surface hover:text-glitch-text"
            aria-label="Notification settings"
          >
            <Settings className="size-4" />
          </Link>
        </div>
        {latest.length === 0 ? (
          <div className="px-4 py-10 text-center">
            <p className="text-sm font-medium text-glitch-text">All caught up</p>
            <p className="mt-1 text-xs text-glitch-muted">
              No notifications in this local preview.
            </p>
          </div>
        ) : (
          <ScrollArea className="h-[min(22rem,50vh)]">
            <ul className="divide-y divide-glitch-border/40 py-1">
              {latest.map((n) => (
                <li key={n.id}>
                  <NotificationRow notification={n} compact />
                </li>
              ))}
            </ul>
          </ScrollArea>
        )}
        <div className="border-t border-glitch-border/70 p-2">
          <Link
            href="/app/notifications"
            className={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "h-8 w-full justify-center text-xs text-glitch-accent",
            )}
          >
            Open Notification Center
          </Link>
        </div>
      </PopoverContent>
    </Popover>
  );
}
