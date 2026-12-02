"use client";

import type { MessagingConnectionState } from "@/data/community/types";
import { useT } from "@/i18n/provider";
import { connectionBlocksSend } from "@/lib/community/messaging-connection";
import { cn } from "@/lib/utils";

export function OfflineDraftNotice({
  state,
  className,
}: {
  state: MessagingConnectionState;
  className?: string;
}) {
  const t = useT();
  if (state === "ACCESS_REVOKED") return null;
  if (!connectionBlocksSend(state)) return null;

  return (
    <p
      className={cn(
        "mb-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-800 dark:text-amber-100/90",
        className,
      )}
      role="status"
    >
      {state === "OFFLINE"
        ? t("connection.draftOffline")
        : state === "RECONNECTING"
          ? t("connection.draftReconnecting")
          : state === "CATCHING_UP"
            ? t("connection.draftCatchingUp")
            : t("connection.draftInterrupted")}
    </p>
  );
}
