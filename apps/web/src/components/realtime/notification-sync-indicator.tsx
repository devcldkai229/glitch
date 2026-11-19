"use client";

import { RefreshCw, WifiOff } from "lucide-react";

import { Button } from "@/components/ui/button";
import type { NotificationConnectionState } from "@/data/notification/types";
import { cn } from "@/lib/utils";

export function NotificationSyncIndicator({
  state,
  onRetry,
  className,
}: {
  state: NotificationConnectionState;
  onRetry?: () => void;
  className?: string;
}) {
  if (state === "CONNECTED") return null;

  const offline = state === "OFFLINE";

  return (
    <div
      className={cn(
        "flex items-center gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-100/90",
        className,
      )}
      role="status"
      aria-live="polite"
      aria-atomic="true"
    >
      <WifiOff className="size-3.5 shrink-0" aria-hidden />
      <span className="min-w-0 flex-1">
        {offline
          ? "Inbox may be stale (local preview) — last known fixtures shown; not current."
          : "Reconnecting notification sync (local preview) — not a WebSocket session."}
      </span>
      {onRetry ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 gap-1 border-current/30 text-[11px]"
          onClick={onRetry}
        >
          <RefreshCw className="size-3" aria-hidden />
          Retry
        </Button>
      ) : null}
    </div>
  );
}
