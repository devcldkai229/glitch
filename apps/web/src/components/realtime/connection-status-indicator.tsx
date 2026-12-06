"use client";

import type { MessagingConnectionState } from "@/data/community/types";
import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

const DOT: Record<
  Exclude<MessagingConnectionState, "CONNECTED">,
  string
> = {
  RECONNECTING: "bg-amber-400/90 animate-pulse motion-reduce:animate-none",
  CATCHING_UP: "bg-sky-400/90 animate-pulse motion-reduce:animate-none",
  OFFLINE: "bg-amber-500/80",
  SYNC_INTERRUPTED: "bg-red-400/80",
  ACCESS_REVOKED: "bg-red-500/70",
};

/** Compact status dot — CONNECTED renders nothing. */
export function ConnectionStatusIndicator({
  state,
  className,
}: {
  state: MessagingConnectionState;
  className?: string;
}) {
  const t = useT();
  if (state === "CONNECTED") return null;
  return (
    <span
      className={cn("inline-flex items-center gap-1.5", className)}
      title={t(`connection.${state}.label`)}
      role="status"
      aria-live="polite"
      aria-atomic="true"
    >
      <span
        className={cn("size-1.5 shrink-0 rounded-full", DOT[state])}
        aria-hidden
      />
      <span className="sr-only">{t("connection.status", { state: t(`connection.${state}.label`) })}</span>
    </span>
  );
}
