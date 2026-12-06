"use client";

import { useT } from "@/i18n/provider";
import { connectionBannerCopy } from "@/lib/community/messaging-connection";
import type { MessagingConnectionState } from "@/data/community/types";
import { cn } from "@/lib/utils";

/** Indeterminate catch-up chrome — no fake % meters. */
export function SyncProgressNotice({
  state,
  className,
}: {
  state: MessagingConnectionState;
  className?: string;
}) {
  const t = useT();
  if (state !== "CATCHING_UP") return null;
  const banner = connectionBannerCopy(state);
  if (!banner) return null;

  return (
    <div
      className={cn(
        "border-b border-sky-500/30 bg-sky-500/10 px-4 py-2 text-xs text-sky-800 dark:text-sky-100/90 motion-safe:animate-in motion-safe:fade-in-0 motion-safe:duration-200",
        className,
      )}
      role="status"
      aria-live="polite"
      aria-atomic="true"
    >
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <p className="font-medium">{t(`${banner.key}.label`)}</p>
          <p className="text-[10px] opacity-80">{t(`${banner.key}.detail`)}</p>
        </div>
        <div
          className="h-1 w-16 overflow-hidden rounded-full bg-sky-500/20"
          aria-hidden
        >
          <div className="h-full w-1/2 rounded-full bg-sky-400/70 motion-safe:animate-pulse motion-reduce:animate-none" />
        </div>
      </div>
    </div>
  );
}
