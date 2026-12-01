"use client";

import { Check, Plus } from "lucide-react";
import { toast } from "sonner";

import { useFollowAction, useFollowRelation } from "@/hooks/use-follows";
import { useT } from "@/i18n/provider";

/** A compact "+ Follow" on the player (hidden once following; Identity decides). */
export function FollowPill({ userId }: { userId: string }) {
  const t = useT();
  const rel = useFollowRelation(userId);
  const act = useFollowAction();
  const state = rel.data?.following ?? null;
  if (rel.isError || rel.isPending) return null;
  if (state === "ACCEPTED" || state === "PENDING") {
    return (
      <span className="inline-flex h-7 shrink-0 items-center gap-1 rounded-full bg-white/15 px-2.5 text-xs font-semibold whitespace-nowrap text-white" data-testid="live-following">
        <Check className="size-3.5" aria-hidden /> {state === "ACCEPTED" ? t("glints.follow.following") : t("glints.follow.requested")}
      </span>
    );
  }
  return (
    <button
      type="button"
      disabled={act.isPending}
      onClick={() => act.mutate({ op: "follow", userId }, { onError: () => toast.error(t("glints.follow.error")) })}
      className="inline-flex h-7 shrink-0 items-center gap-1 rounded-full bg-rose-500 px-3 text-xs font-semibold whitespace-nowrap text-white outline-none transition hover:bg-rose-600 focus-visible:ring-2 focus-visible:ring-rose-300 disabled:opacity-60"
      data-testid="live-follow"
    >
      <Plus className="size-3.5" aria-hidden /> {t("glints.follow.follow")}
    </button>
  );
}
