"use client";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/** Compact jump / last-read chrome for the timeline. */
export function NewMessagesIndicator({
  onJumpLatest,
  onReturnLastRead,
  className,
}: {
  onJumpLatest?: () => void;
  onReturnLastRead?: () => void;
  className?: string;
}) {
  if (!onJumpLatest && !onReturnLastRead) return null;

  return (
    <div
      className={cn(
        "pointer-events-none absolute inset-x-0 bottom-3 z-10 flex justify-center gap-2 px-3",
        className,
      )}
    >
      <div className="pointer-events-auto flex flex-wrap items-center justify-center gap-1.5 rounded-full border border-glitch-border/70 bg-glitch-bg/95 px-2 py-1 shadow-md backdrop-blur-sm">
        {onReturnLastRead ? (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-7 text-[11px]"
            onClick={onReturnLastRead}
          >
            Last read
          </Button>
        ) : null}
        {onJumpLatest ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-[11px]"
            onClick={onJumpLatest}
          >
            Jump to latest
          </Button>
        ) : null}
      </div>
    </div>
  );
}
