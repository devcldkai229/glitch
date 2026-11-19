"use client";

import type { MessagingConnectionState } from "@/data/community/types";
import { connectionBlocksSend } from "@/lib/community/messaging-connection";
import { cn } from "@/lib/utils";

export function OfflineDraftNotice({
  state,
  className,
}: {
  state: MessagingConnectionState;
  className?: string;
}) {
  if (state === "ACCESS_REVOKED") return null;
  if (!connectionBlocksSend(state)) return null;

  return (
    <p
      className={cn(
        "mb-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-100/90",
        className,
      )}
      role="status"
    >
      {state === "OFFLINE"
        ? "You're offline — messages stay in the draft. Nothing is marked delivered."
        : state === "RECONNECTING"
          ? "Reconnecting — draft preserved. Send stays local-blocked until connected."
          : state === "CATCHING_UP"
            ? "Catching up — wait for sync preview before sending."
            : "Sync interrupted — draft preserved. Retry from the banner when ready."}
    </p>
  );
}
