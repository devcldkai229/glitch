"use client";

import { RefreshCw } from "lucide-react";

import { Button } from "@/components/ui/button";
import type { MessagingConnectionState } from "@/data/community/types";
import { useT } from "@/i18n/provider";
import { connectionBannerCopy } from "@/lib/community/messaging-connection";
import { cn } from "@/lib/utils";

export function ReconnectBanner({
  state,
  onRetry,
  className,
}: {
  state: MessagingConnectionState;
  onRetry?: () => void;
  className?: string;
}) {
  const t = useT();
  const banner = connectionBannerCopy(state);
  if (!banner || state === "CATCHING_UP") return null;

  return (
    <div
      className={cn(
        "flex items-center gap-2 border-b px-4 py-2 text-xs motion-safe:animate-in motion-safe:fade-in-0 motion-safe:duration-200",
        banner.tone === "warn" &&
          "border-amber-500/30 bg-amber-500/10 text-amber-800 dark:text-amber-100/90",
        banner.tone === "danger" &&
          "border-red-500/30 bg-red-500/10 text-red-800 dark:text-red-100/90",
        banner.tone === "info" &&
          "border-sky-500/30 bg-sky-500/10 text-sky-800 dark:text-sky-100/90",
        className,
      )}
      role="status"
      aria-live="polite"
      aria-atomic="true"
    >
      <div className="min-w-0 flex-1">
        <p className="font-medium">{t(`${banner.key}.label`)}</p>
        <p className="text-[10px] opacity-80">{t(`${banner.key}.detail`)}</p>
      </div>
      {banner.showRetry && onRetry ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 gap-1 border-current/30 text-[11px]"
          onClick={onRetry}
        >
          <RefreshCw className="size-3" aria-hidden />
          {t("connection.retry")}
        </Button>
      ) : null}
    </div>
  );
}
