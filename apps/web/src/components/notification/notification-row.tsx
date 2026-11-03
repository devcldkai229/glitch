"use client";

import { Check, X } from "lucide-react";

import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  notificationCommunityMeta,
} from "@/data/notification/fixtures";
import type { SampleNotification } from "@/data/notification/types";
import {
  communityAccentClass,
  communityEdgeClass,
} from "@/lib/home/community-accent";
import { formatRelativeTime } from "@/lib/notification/group-by-date";
import { cn } from "@/lib/utils";
import { useNotificationPreviewStore } from "@/stores/notification-preview-store";

export function NotificationRow({
  notification,
  compact,
}: {
  notification: SampleNotification;
  compact?: boolean;
}) {
  const markRead = useNotificationPreviewStore((s) => s.markRead);
  const dismiss = useNotificationPreviewStore((s) => s.dismiss);
  const setDetailId = useNotificationPreviewStore((s) => s.setDetailId);
  const unread = notification.readAt == null;
  const meta = notification.communityId
    ? notificationCommunityMeta(notification.communityId)
    : null;
  const letter =
    notification.actor?.lettermark ?? meta?.lettermark ?? "!";

  return (
    <article
      className={cn(
        "group relative flex gap-3 px-3 py-2.5 motion-safe:transition-colors motion-safe:duration-200",
        compact ? "px-2.5 py-2" : "sm:px-4",
        unread ? "bg-glitch-surface/25" : "hover:bg-glitch-surface/20",
        notification.featured &&
          "my-1 rounded-xl border border-glitch-border/50 bg-glitch-surface/30",
      )}
    >
      {meta ? (
        <span
          aria-hidden
          className={cn(
            "absolute top-3 bottom-3 left-0 w-0.5 rounded-full opacity-80",
            communityEdgeClass(meta.accent),
          )}
        />
      ) : null}
      <Avatar
        className={cn(
          compact ? "size-8" : "size-9",
          meta && !notification.actor
            ? communityAccentClass(meta.accent)
            : undefined,
        )}
      >
        <AvatarFallback>{letter}</AvatarFallback>
      </Avatar>
      <button
        type="button"
        className="min-w-0 flex-1 text-left outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent/50"
        onClick={() => {
          markRead(notification.id);
          setDetailId(notification.id);
        }}
      >
        <div className="flex items-start gap-2">
          <div className="min-w-0 flex-1">
            <p
              className={cn(
                "text-sm leading-snug text-glitch-text",
                unread && "font-medium",
              )}
            >
              {notification.title}
            </p>
            <p className="mt-0.5 line-clamp-2 text-xs text-glitch-muted">
              {notification.bodyPreview}
            </p>
            <p className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px] text-glitch-muted">
              {meta ? (
                <span className="truncate">{meta.name}</span>
              ) : null}
              {notification.target.channelName ? (
                <>
                  <span aria-hidden>·</span>
                  <span>#{notification.target.channelName}</span>
                </>
              ) : null}
              <span aria-hidden>·</span>
              <time dateTime={notification.createdAt}>
                {formatRelativeTime(notification.createdAt)}
              </time>
              {notification.type === "SYSTEM" ? (
                <>
                  <span aria-hidden>·</span>
                  <span className="uppercase tracking-wide text-[10px]">
                    System
                  </span>
                </>
              ) : null}
            </p>
          </div>
          {unread ? (
            <span
              className="mt-1.5 size-2 shrink-0 rounded-full bg-glitch-accent"
              aria-label="Unread"
            />
          ) : null}
        </div>
      </button>
      {!compact ? (
        <div className="flex shrink-0 flex-col gap-0.5 opacity-0 motion-safe:transition-opacity group-hover:opacity-100 group-focus-within:opacity-100 max-sm:opacity-100">
          {unread ? (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="h-7 w-7 p-0 text-glitch-muted"
              aria-label="Mark as read"
              onClick={() => markRead(notification.id)}
            >
              <Check className="size-3.5" />
            </Button>
          ) : null}
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-7 w-7 p-0 text-glitch-muted"
            aria-label="Dismiss"
            onClick={() => dismiss(notification.id)}
          >
            <X className="size-3.5" />
          </Button>
        </div>
      ) : null}
    </article>
  );
}
