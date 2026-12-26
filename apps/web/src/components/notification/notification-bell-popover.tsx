"use client";

import { Bell, BellOff, CheckCheck, Settings } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { LiveNotificationRow } from "@/components/notification/live-notification-row";
import { Button, buttonVariants } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from "@/components/ui/popover";
import { ScrollArea } from "@/components/ui/scroll-area";
import { useLiveNotifications, useNotificationActions } from "@/hooks/notification/use-live-notifications";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

/**
 * Bell with the unread badge from the shell aggregate (kept live by realtime
 * events). The latest notifications load only when the popover opens.
 */
export function NotificationBellPopover({
  className,
  iconClassName,
  label,
  showLabel,
  labelClassName,
  side = "right",
}: {
  className?: string;
  iconClassName?: string;
  label?: string;
  showLabel?: boolean;
  labelClassName?: string;
  side?: "top" | "bottom" | "left" | "right";
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const list = useLiveNotifications("all", { limit: 8, enabled: open });
  const { markAll } = useNotificationActions();
  const unread = list.unread;
  const badge = unread <= 0 ? null : list.capped || unread > 99 ? "99+" : String(unread);

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <button
            type="button"
            className={cn("relative inline-flex items-center justify-center outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent", className)}
            aria-label={badge ? `${label}, ${badge} unread` : label}
          />
        }
      >
        <Bell className={cn("size-5", iconClassName)} aria-hidden />
        {showLabel ? <span className={cn("text-[10px]", labelClassName)}>{label ?? t("notif.alerts")}</span> : null}
        {badge ? (
          <span className="absolute -top-0.5 -right-0.5 flex h-4.5 min-w-4.5 items-center justify-center rounded-full bg-glitch-unread px-1 text-[10px] font-bold text-white ring-2 ring-glitch-bg">
            {badge}
          </span>
        ) : null}
      </PopoverTrigger>
      <PopoverContent align="end" side={side} sideOffset={12} className="w-[min(100vw-1.5rem,24rem)] overflow-hidden p-0">
        <div className="flex items-center justify-between gap-2 border-b border-glitch-border/70 px-4 py-3">
          <PopoverTitle className="font-display text-base">{t("notif.title")}</PopoverTitle>
          <div className="flex items-center gap-1">
            <Button size="sm" variant="ghost" disabled={unread === 0 || markAll.isPending} onClick={() => markAll.mutate(undefined)}>
              <CheckCheck /> {t("misc.markAllRead")}
            </Button>
            <Link
              href="/app/notifications/settings"
              onClick={() => setOpen(false)}
              className={cn(buttonVariants({ variant: "ghost", size: "icon-sm" }))}
              aria-label={t("notif.settings")}
            >
              <Settings />
            </Link>
          </div>
        </div>
        {list.isPending ? (
          <div className="p-4">
            <ListSkeleton rows={4} />
          </div>
        ) : list.isError ? (
          <ErrorState compact onRetry={() => void list.refetch()} />
        ) : list.items.length === 0 ? (
          <EmptyState compact icon={BellOff} title={t("notif.caughtUp")} description={t("notif.caughtUpBody")} />
        ) : (
          <ScrollArea className="h-[min(26rem,60vh)]">
            <ul className="space-y-0.5 p-1.5">
              {list.items.map((n) => (
                <li key={n.id}>
                  <LiveNotificationRow n={n} compact onNavigate={() => setOpen(false)} />
                </li>
              ))}
            </ul>
          </ScrollArea>
        )}
        <div className="border-t border-glitch-border/70 p-2">
          <Link
            href="/app/notifications"
            onClick={() => setOpen(false)}
            className={cn(buttonVariants({ variant: "ghost", size: "sm" }), "w-full justify-center text-glitch-accent")}
          >
            {t("misc.seeAllNotifications")}
          </Link>
        </div>
      </PopoverContent>
    </Popover>
  );
}
