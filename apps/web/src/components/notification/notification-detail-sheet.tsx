"use client";

import Link from "next/link";
import { ExternalLink } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { notificationCommunityMeta } from "@/data/notification/fixtures";
import { useNotificationPreviewStore } from "@/stores/notification-preview-store";

export function NotificationDetailSheet() {
  const detailId = useNotificationPreviewStore((s) => s.detailId);
  const setDetailId = useNotificationPreviewStore((s) => s.setDetailId);
  const notifications = useNotificationPreviewStore((s) => s.notifications);
  const markRead = useNotificationPreviewStore((s) => s.markRead);
  const dismiss = useNotificationPreviewStore((s) => s.dismiss);
  const item = notifications.find((n) => n.id === detailId);

  return (
    <Sheet
      open={Boolean(detailId)}
      onOpenChange={(o) => {
        if (!o) setDetailId(null);
      }}
    >
      <SheetContent
        side="right"
        className="w-full border-glitch-border bg-glitch-bg sm:max-w-md"
      >
        {item ? (
          <>
            <SheetHeader>
              <SheetTitle className="font-display text-left">
                Activity preview
              </SheetTitle>
              <SheetDescription className="text-left">
                Local target lookup — not Notification Service ACL recheck.
              </SheetDescription>
            </SheetHeader>
            <div className="mt-4 space-y-4 px-1">
              <TargetBody item={item} />
              <div className="flex flex-wrap gap-2">
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => markRead(item.id)}
                >
                  Mark read
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => dismiss(item.id)}
                >
                  Dismiss
                </Button>
                {item.target.access === "ALLOWED" && item.target.href ? (
                  <Link
                    href={item.target.href}
                    className="inline-flex h-8 items-center gap-1 rounded-lg border border-glitch-border px-3 text-xs text-glitch-accent"
                    onClick={() => setDetailId(null)}
                  >
                    Open destination
                    <ExternalLink className="size-3" />
                  </Link>
                ) : null}
              </div>
            </div>
          </>
        ) : null}
      </SheetContent>
    </Sheet>
  );
}

function TargetBody({
  item,
}: {
  item: NonNullable<
    ReturnType<typeof useNotificationPreviewStore.getState>["notifications"][0]
  >;
}) {
  const meta = item.communityId
    ? notificationCommunityMeta(item.communityId)
    : null;
  const { access } = item.target;

  if (access === "RESTRICTED") {
    return (
      <RestrictedCard
        title="This conversation is no longer available to you."
        detail="Membership or channel access was revoked in this fixture. Private content is not shown."
      />
    );
  }
  if (access === "DELETED") {
    return (
      <RestrictedCard
        title="Source message deleted"
        detail="The original message is gone. Preview stays redacted."
      />
    );
  }
  if (access === "EXPIRED") {
    return (
      <RestrictedCard
        title="Notification expired"
        detail="Past retention window (N2 janitor preview). Destination is unavailable."
      />
    );
  }

  return (
    <div className="rounded-xl border border-glitch-border/70 bg-glitch-surface/30 p-4">
      <p className="text-[11px] uppercase tracking-wide text-glitch-muted">
        {item.type}
        {meta ? ` · ${meta.name}` : ""}
        {item.target.channelName ? ` · #${item.target.channelName}` : ""}
      </p>
      <h3 className="mt-2 font-display text-base font-semibold text-glitch-text">
        {item.target.previewTitle ?? item.title}
      </h3>
      <p className="mt-2 whitespace-pre-wrap text-sm leading-relaxed text-glitch-text/90">
        {item.target.previewBody ?? item.bodyPreview}
      </p>
      {item.actor ? (
        <p className="mt-3 text-xs text-glitch-muted">
          From {item.actor.displayName} (@{item.actor.handle})
        </p>
      ) : null}
    </div>
  );
}

function RestrictedCard({
  title,
  detail,
}: {
  title: string;
  detail: string;
}) {
  return (
    <div className="rounded-xl border border-dashed border-glitch-border/70 bg-glitch-surface/20 px-4 py-6 text-center">
      <p className="font-medium text-glitch-text">{title}</p>
      <p className="mt-2 text-xs text-glitch-muted">{detail}</p>
    </div>
  );
}
