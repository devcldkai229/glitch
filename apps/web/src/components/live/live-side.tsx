"use client";

import Link from "next/link";
import { Check, Plus, RefreshCw } from "lucide-react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { useLiveList } from "@/hooks/live/use-live";
import { useFollowAction, useFollowRelation } from "@/hooks/use-follows";
import { useFormat, useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

/**
 * "Suggested LIVE" column beside the player: who else is live now (the
 * discovery list the viewer may watch), with the viewer count; the current
 * live is highlighted. Hidden when nobody else is live.
 */
export function SuggestedLives({ current, className }: { current: string; className?: string }) {
  const t = useT();
  const fmt = useFormat();
  const q = useLiveList("broadcasts/live", { limit: 20, refetchMs: 15_000 });
  const items = q.data?.items ?? [];
  return (
    <aside className={cn("min-h-0 space-y-2", className)} aria-label={t("live.suggested")} data-testid="live-suggested">
      <div className="flex items-center justify-between px-1">
        <h2 className="text-sm font-semibold text-glitch-muted">{t("live.suggested")}</h2>
        <button
          type="button"
          onClick={() => void q.refetch()}
          aria-label={t("live.suggestedRefresh")}
          title={t("live.suggestedRefresh")}
          className="grid size-7 place-items-center rounded-full text-glitch-muted outline-none hover:bg-glitch-surface-2 hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          <RefreshCw className={cn("size-3.5", q.isFetching && "motion-safe:animate-spin")} aria-hidden />
        </button>
      </div>
      {q.isPending ? (
        <ul className="space-y-1.5">
          {Array.from({ length: 6 }, (_, i) => (
            <li key={i} className="h-12 animate-pulse rounded-xl bg-glitch-surface" />
          ))}
        </ul>
      ) : items.length === 0 ? (
        <p className="px-1 text-xs text-glitch-muted">{t("live.suggestedEmpty")}</p>
      ) : (
        <ul className="scroll-quiet max-h-[calc(100dvh-10rem)] space-y-0.5 overflow-y-auto pr-1">
          {items.map((b) => {
            const host = q.data?.profiles[b.host_user_id];
            const on = b.id === current;
            return (
              <li key={b.id}>
                <Link
                  href={`/app/live/${b.id}`}
                  aria-current={on ? "page" : undefined}
                  className={cn(
                    "flex items-center gap-2.5 rounded-xl px-2 py-1.5 outline-none transition focus-visible:ring-2 focus-visible:ring-glitch-accent",
                    on ? "bg-glitch-surface-2" : "hover:bg-glitch-surface",
                  )}
                >
                  <span className="relative shrink-0 rounded-full p-0.5 ring-2 ring-glitch-danger">
                    <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="sm" />
                    <span className="absolute -bottom-1 left-1/2 -translate-x-1/2 rounded bg-glitch-danger px-1 text-[8px] leading-3 font-bold text-white">
                      LIVE
                    </span>
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-semibold text-glitch-text">{host?.displayName ?? "…"}</span>
                    <span className="block truncate text-xs text-glitch-muted">{b.title}</span>
                  </span>
                  <span className="shrink-0 text-xs text-glitch-muted tabular-nums">{fmt.number(b.viewers)}</span>
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </aside>
  );
}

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
