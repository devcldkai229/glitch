"use client";

import Link from "next/link";
import { useMemo } from "react";
import { CheckCheck, Settings } from "lucide-react";

import { NotificationDetailSheet } from "@/components/notification/notification-detail-sheet";
import { NotificationRow } from "@/components/notification/notification-row";
import { NotificationSyncIndicator } from "@/components/realtime/notification-sync-indicator";
import { Button, buttonVariants } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import type { NotificationPresentationFilter } from "@/data/notification/types";
import { groupNotificationsByDate } from "@/lib/notification/group-by-date";
import { unreadCount } from "@/lib/notification/preference-resolve";
import { cn } from "@/lib/utils";
import { useNotificationPreviewStore } from "@/stores/notification-preview-store";

const PRESENTATION: {
  id: NotificationPresentationFilter;
  label: string;
}[] = [
  { id: "all", label: "All types" },
  { id: "mentions", label: "Mentions" },
  { id: "replies", label: "Replies" },
  { id: "community", label: "Community updates" },
];

export function NotificationCenter() {
  const listFilter = useNotificationPreviewStore((s) => s.listFilter);
  const setListFilter = useNotificationPreviewStore((s) => s.setListFilter);
  const presentationFilter = useNotificationPreviewStore(
    (s) => s.presentationFilter,
  );
  const setPresentationFilter = useNotificationPreviewStore(
    (s) => s.setPresentationFilter,
  );
  const markAllRead = useNotificationPreviewStore((s) => s.markAllRead);
  const connectionState = useNotificationPreviewStore((s) => s.connectionState);
  const setConnectionState = useNotificationPreviewStore(
    (s) => s.setConnectionState,
  );
  const lastNotice = useNotificationPreviewStore((s) => s.lastNotice);
  const notifications = useNotificationPreviewStore((s) => s.notifications);
  const items = useMemo(() => {
    return notifications
      .filter((n) => n.state !== "CANCELLED")
      .filter((n) => (listFilter === "unread" ? n.readAt == null : true))
      .filter((n) => {
        if (presentationFilter === "mentions") return n.type === "MENTION";
        if (presentationFilter === "replies") return n.type === "REPLY";
        if (presentationFilter === "community")
          return n.type === "SYSTEM" || n.type === "INVITE";
        return true;
      })
      .sort(
        (a, b) =>
          new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
      );
  }, [notifications, listFilter, presentationFilter]);
  const unread = unreadCount(notifications);
  const groups = groupNotificationsByDate(items);

  return (
    <div className="mx-auto flex min-h-0 w-full max-w-3xl flex-1 flex-col px-4 py-6 sm:px-6">
      <header className="shrink-0 space-y-4 border-b border-glitch-border/60 pb-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
              Your activity
            </h1>
            <p className="mt-1 max-w-md text-sm text-glitch-muted">
              The conversations and updates that matter to you.
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-8 gap-1.5 text-xs"
              disabled={unread === 0}
              onClick={() => markAllRead()}
            >
              <CheckCheck className="size-3.5" aria-hidden />
              Mark all as read
            </Button>
            <Link
              href="/app/notifications/settings"
              className={cn(
                buttonVariants({ variant: "ghost", size: "sm" }),
                "h-8 gap-1.5 text-xs text-glitch-muted",
              )}
            >
              <Settings className="size-3.5" aria-hidden />
              Settings
            </Link>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div
            role="tablist"
            aria-label="Inbox"
            className="inline-flex rounded-lg border border-glitch-border/70 bg-glitch-surface/30 p-0.5"
          >
            {(
              [
                ["all", "All"],
                ["unread", "Unread"],
              ] as const
            ).map(([id, label]) => (
              <button
                key={id}
                type="button"
                role="tab"
                aria-selected={listFilter === id}
                className={cn(
                  "rounded-md px-3 py-1.5 text-xs font-medium motion-safe:transition-colors",
                  listFilter === id
                    ? "bg-glitch-bg text-glitch-text shadow-sm"
                    : "text-glitch-muted hover:text-glitch-text",
                )}
                onClick={() => setListFilter(id)}
              >
                {label}
                {id === "unread" && unread > 0 ? (
                  <span className="ml-1.5 tabular-nums text-glitch-accent">
                    {unread > 99 ? "99+" : unread}
                  </span>
                ) : null}
              </button>
            ))}
          </div>
          <div className="flex flex-wrap gap-1">
            {PRESENTATION.map((f) => (
              <button
                key={f.id}
                type="button"
                className={cn(
                  "rounded-full px-2.5 py-1 text-[11px] motion-safe:transition-colors",
                  presentationFilter === f.id
                    ? "bg-glitch-accent/15 text-glitch-accent"
                    : "text-glitch-muted hover:bg-glitch-surface/50 hover:text-glitch-text",
                )}
                onClick={() => setPresentationFilter(f.id)}
              >
                {f.label}
              </button>
            ))}
          </div>
        </div>

        <NotificationSyncIndicator
          state={connectionState}
          onRetry={() => setConnectionState("CONNECTED")}
        />
        {lastNotice ? (
          <p className="text-[11px] text-glitch-muted" role="status">
            {lastNotice}
          </p>
        ) : null}
      </header>

      <ScrollArea className="mt-2 min-h-0 flex-1">
        {items.length === 0 ? (
          <EmptyState listFilter={listFilter} />
        ) : (
          <div className="space-y-6 py-4">
            {groups.map((g) => (
              <section key={g.id} aria-labelledby={`notif-group-${g.id}`}>
                <h2
                  id={`notif-group-${g.id}`}
                  className="sticky top-0 z-[1] bg-glitch-bg/90 px-1 py-2 text-[11px] font-medium uppercase tracking-wide text-glitch-muted backdrop-blur-sm"
                >
                  {g.label}
                </h2>
                <ul className="divide-y divide-glitch-border/35">
                  {g.items.map((n) => (
                    <li key={n.id}>
                      <NotificationRow notification={n} />
                    </li>
                  ))}
                </ul>
              </section>
            ))}
          </div>
        )}
      </ScrollArea>

      <NotificationDetailSheet />
    </div>
  );
}

function EmptyState({ listFilter }: { listFilter: "all" | "unread" }) {
  return (
    <div className="flex flex-col items-center justify-center px-4 py-20 text-center">
      <p className="font-display text-lg font-medium text-glitch-text">
        {listFilter === "unread" ? "No unread notifications" : "All caught up"}
      </p>
      <p className="mt-2 max-w-sm text-sm text-glitch-muted">
        {listFilter === "unread"
          ? "You have no unread items in this filter. Switch to All to review history."
          : "When Mentions, Replies, Invites, and System updates arrive, they will show here."}
      </p>
    </div>
  );
}
