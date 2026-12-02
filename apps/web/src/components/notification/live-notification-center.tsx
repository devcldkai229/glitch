"use client";

import { AtSign, Bell, BellOff, CheckCheck, Inbox, Reply, Settings, ShieldAlert } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";

import { PageHeader } from "@/components/common/layout";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { LiveNotificationRow } from "@/components/notification/live-notification-row";
import { Button, buttonVariants } from "@/components/ui/button";
import { useLiveNotifications, useNotificationActions } from "@/hooks/notification/use-live-notifications";
import { groupByDay } from "@/lib/notification/live";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

type Kind = "all" | "MENTION" | "REPLY" | "SYSTEM";

const KINDS: { id: Kind; icon: typeof Bell }[] = [
  { id: "all", icon: Inbox },
  { id: "MENTION", icon: AtSign },
  { id: "REPLY", icon: Reply },
  { id: "SYSTEM", icon: ShieldAlert },
];

/** Notification Center (#1, #5, #6): tabs, type chips, day groups, infinite list. */
export function LiveNotificationCenter() {
  const t = useT();
  const [filter, setFilter] = useState<"all" | "unread">("all");
  const [kind, setKind] = useState<Kind>("all");
  const list = useLiveNotifications(filter, { limit: 30 });
  const { markAll } = useNotificationActions();
  const groups = useMemo(
    () => groupByDay(kind === "all" ? list.items : list.items.filter((n) => n.type === kind)),
    [list.items, kind],
  );

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-6 px-4 py-6 sm:px-6">
      <PageHeader
        icon={Bell}
        title={t("notif.title")}
        subtitle={list.unread > 0 ? t("notif.unreadCount", { count: list.capped ? "99+" : list.unread }) : t("notif.upToDate")}
        actions={
          <>
            <Button variant="outline" size="sm" disabled={list.unread === 0 || markAll.isPending} onClick={() => markAll.mutate(undefined)}>
              <CheckCheck /> {t("notif.markAllRead")}
            </Button>
            <Link href="/app/notifications/settings" className={buttonVariants({ variant: "ghost", size: "icon" })} aria-label={t("notif.settings")}>
              <Settings />
            </Link>
          </>
        }
      />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div role="tablist" aria-label={t("notif.show")} className="inline-flex rounded-xl bg-glitch-surface-2 p-1">
          {(["all", "unread"] as const).map((f) => (
            <button
              key={f}
              role="tab"
              aria-selected={filter === f}
              onClick={() => setFilter(f)}
              className={cn(
                "rounded-lg px-4 py-1.5 text-sm font-medium transition-colors",
                filter === f ? "bg-glitch-surface text-glitch-text shadow-sm" : "text-glitch-muted hover:text-glitch-text",
              )}
            >
              {f === "all" ? t("notif.all") : t("notif.unread")}
            </button>
          ))}
        </div>
        <div className="flex flex-wrap gap-1.5" aria-label={t("notif.type")}>
          {KINDS.map((k) => (
            <button
              key={k.id}
              onClick={() => setKind(k.id)}
              aria-pressed={kind === k.id}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium transition-colors",
                kind === k.id
                  ? "border-glitch-accent/50 bg-glitch-accent/10 text-glitch-accent"
                  : "border-glitch-border text-glitch-muted hover:border-glitch-muted hover:text-glitch-text",
              )}
            >
              <k.icon className="size-3.5" aria-hidden /> {t(`notif.kinds.${k.id}`)}
            </button>
          ))}
        </div>
      </div>

      <div className="rounded-2xl border border-glitch-border/70 bg-glitch-surface p-2 sm:p-3">
        {list.isPending ? (
          <div className="p-3">
            <ListSkeleton rows={6} />
          </div>
        ) : list.isError ? (
          <ErrorState onRetry={() => void list.refetch()} />
        ) : groups.length === 0 ? (
          <EmptyState
            icon={BellOff}
            title={filter === "unread" ? t("notif.emptyUnread") : t("notif.empty")}
            description={t("notif.emptyBody")}
          />
        ) : (
          <div className="space-y-4">
            {groups.map((g) => (
              <section key={g.label} aria-label={g.label}>
                <h2 className="px-3 pt-2 pb-1 text-xs font-semibold tracking-wide text-glitch-muted uppercase">{g.label}</h2>
                <ul className="space-y-0.5">
                  {g.items.map((n) => (
                    <li key={n.id}>
                      <LiveNotificationRow n={n} />
                    </li>
                  ))}
                </ul>
              </section>
            ))}
            {list.hasNextPage ? (
              <div className="flex justify-center pb-2">
                <Button variant="outline" size="sm" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
                  {list.isFetchingNextPage ? t("notif.loading") : t("notif.showOlder")}
                </Button>
              </div>
            ) : null}
          </div>
        )}
      </div>
    </div>
  );
}
