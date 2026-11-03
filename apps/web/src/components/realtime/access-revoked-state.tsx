"use client";

import { ShieldOff } from "lucide-react";

import { cn } from "@/lib/utils";

/** Hides protected channel content when ACCESS_REVOKED (promptui4 Scenario E). */
export function AccessRevokedState({
  channelName,
  className,
}: {
  channelName?: string;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "mx-auto flex min-h-0 flex-1 flex-col items-center justify-center px-6 py-16 text-center",
        className,
      )}
      role="status"
      aria-live="polite"
    >
      <ShieldOff
        className="mb-4 size-10 text-glitch-muted"
        aria-hidden
      />
      <h2 className="font-display text-xl font-semibold text-glitch-text">
        You no longer have access to this channel.
      </h2>
      <p className="mt-3 max-w-sm text-sm text-glitch-muted">
        {channelName
          ? `Protected messages in #${channelName} are hidden in this local preview.`
          : "Protected messages are hidden in this local preview."}{" "}
        This is a fixture permission state — not a live ACL check.
      </p>
    </div>
  );
}
