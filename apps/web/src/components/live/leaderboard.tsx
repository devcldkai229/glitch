"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Crown, Radio, Trophy } from "lucide-react";

import { EmptyState, ErrorState } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar } from "@/components/cosmetics/decorations";
import { LiveSidebar } from "@/components/live/discover/live-sidebar";
import { PODIUM } from "@/components/live/engagement";
import { CoinMark } from "@/components/live/topup-dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { useLeaderboard, useProfileRefs, type LeaderPeriod, type LeaderSide, type Ranked } from "@/hooks/live/use-engagement";
import { useLiveDiscover } from "@/hooks/live/use-live";
import { useFormat, useT } from "@/i18n/provider";
import type { ProfileRef } from "@/lib/community/mappers";
import { cn } from "@/lib/utils";

const TAB = "rounded-full px-3.5 py-1.5 text-sm outline-none transition focus-visible:ring-2 focus-visible:ring-glitch-accent";

/** "Ends in 5h 12m" for the current day / week window. */
function useEndsIn(to: string | undefined): string {
  const t = useT();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(id);
  }, []);
  if (!to) return "";
  const ms = Math.max(0, Date.parse(to) - now);
  const d = Math.floor(ms / 86_400_000);
  const h = Math.floor((ms % 86_400_000) / 3_600_000);
  const m = Math.floor((ms % 3_600_000) / 60_000);
  return t("live.engage.endsIn", { time: d > 0 ? `${d}d ${h}h` : `${h}h ${m}m` });
}

function Person({ r, p, liveId, size }: { r: Ranked; p?: ProfileRef; liveId?: string; size: "podium1" | "podium" | "row" }) {
  const t = useT();
  const fmt = useFormat();
  const ring = r.rank <= 3 ? PODIUM[r.rank - 1] : "";
  const avatar = (
    <DecoratedAvatar userId={r.user_id} size={size === "podium1" ? 80 : size === "podium" ? 56 : 32} animate={size === "row" ? "hover" : "always"}>
      <span className={cn("block rounded-full", r.rank <= 3 && cn("ring-[3px]", ring.split(" ")[0]))}>
        <UserAvatar name={p?.displayName ?? "?"} dicebearSeed={p?.avatarSeed ?? null} size={size === "podium1" ? "xl" : size === "podium" ? "lg" : "sm"} />
      </span>
    </DecoratedAvatar>
  );
  const coins = (
    <span className="inline-flex items-center gap-1 font-semibold text-glitch-text tabular-nums">
      <CoinMark className="size-3.5 text-[8px]" />
      {fmt.number(r.coins)}
    </span>
  );
  if (size !== "row") {
    return (
      <div className="flex flex-col items-center gap-2 text-center" data-testid="leader-podium" data-rank={r.rank}>
        <div className="relative">
          {r.rank === 1 ? <Crown className="absolute -top-5 left-1/2 z-10 size-5 -translate-x-1/2 text-amber-300" aria-hidden /> : null}
          {avatar}
          <span className={cn("absolute -bottom-1 left-1/2 z-10 grid size-6 -translate-x-1/2 place-items-center rounded-full bg-glitch-bg text-xs font-bold ring-2", ring)}>{r.rank}</span>
        </div>
        <p className="mt-1 max-w-32 truncate text-sm font-semibold text-glitch-text">{p?.displayName ?? "…"}</p>
        {coins}
        {liveId ? (
          <Link href={`/app/live/${liveId}`} className="inline-flex items-center gap-1 rounded-full bg-glitch-danger px-2 py-0.5 text-[10px] font-bold text-white">
            <Radio className="size-3" aria-hidden /> {t("live.state.LIVE")}
          </Link>
        ) : null}
      </div>
    );
  }
  return (
    <li className="flex items-center gap-3 rounded-xl px-3 py-2 hover:bg-glitch-surface-2" data-testid="leader-row">
      <span className="w-6 text-center font-display text-sm font-semibold text-glitch-muted tabular-nums">{r.rank}</span>
      {avatar}
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm font-medium text-glitch-text">{p?.displayName ?? "…"}</span>
        <span className="text-xs text-glitch-muted">{t("live.engage.giftsCount", { n: fmt.number(r.gifts) })}</span>
      </span>
      {liveId ? (
        <Link href={`/app/live/${liveId}`} className="rounded-full bg-glitch-danger px-2 py-0.5 text-[10px] font-bold text-white">
          {t("live.state.LIVE")}
        </Link>
      ) : null}
      {coins}
    </li>
  );
}

/**
 * Gift leaderboards (GL-ADR-046): creators by Coins received and supporters
 * by Coins sent, today or this week (Vietnam calendar, weeks from Monday).
 * The podium shows the top 3; a creator who is live now links to the live.
 */
export function LiveLeaderboard({ compact = false }: { compact?: boolean }) {
  const t = useT();
  const [period, setPeriod] = useState<LeaderPeriod>("day");
  const [side, setSide] = useState<LeaderSide>("creators");
  const q = useLeaderboard(period, side, compact ? 5 : 20);
  const items = q.data?.items ?? [];
  const refs = useProfileRefs(items.map((x) => x.user_id));
  const names = refs.data ?? {};
  const discover = useLiveDiscover();
  const liveBy = new Map((discover.data?.items ?? []).map((b) => [b.host_user_id, b.id]));
  const endsIn = useEndsIn(q.data?.to);
  const podium = [items[1], items[0], items[2]].filter((x): x is Ranked => Boolean(x));

  return (
    <section className={cn("space-y-5", compact && "rounded-3xl border border-glitch-border bg-glitch-surface p-5")} aria-label={t("live.engage.leaderboard")} data-testid="live-leaderboard">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className={cn("flex items-center gap-2 font-display font-semibold tracking-tight text-glitch-text", compact ? "text-xl" : "text-2xl")}>
          <Trophy className="size-5 text-amber-300" aria-hidden /> {t("live.engage.leaderboard")}
        </h2>
        {endsIn ? <span className="text-xs text-glitch-muted">{endsIn}</span> : null}
      </div>
      <div className="flex flex-wrap gap-2">
        <div role="tablist" aria-label={t("live.engage.period")} className="flex gap-1 rounded-full bg-glitch-surface-2 p-1">
          {(["day", "week"] as const).map((x) => (
            <button key={x} type="button" role="tab" aria-selected={period === x} onClick={() => setPeriod(x)} className={cn(TAB, "py-1", period === x ? "bg-glitch-text font-semibold text-glitch-bg" : "text-glitch-muted hover:text-glitch-text")} data-testid={`leader-period-${x}`}>
              {t(`live.engage.periods.${x}`)}
            </button>
          ))}
        </div>
        <div role="tablist" aria-label={t("live.engage.side")} className="flex gap-1 rounded-full bg-glitch-surface-2 p-1">
          {(["creators", "supporters"] as const).map((x) => (
            <button key={x} type="button" role="tab" aria-selected={side === x} onClick={() => setSide(x)} className={cn(TAB, "py-1", side === x ? "bg-glitch-text font-semibold text-glitch-bg" : "text-glitch-muted hover:text-glitch-text")} data-testid={`leader-side-${x}`}>
              {t(`live.engage.sides.${x}`)}
            </button>
          ))}
        </div>
      </div>
      {q.isPending ? (
        <div className="space-y-2">
          <Skeleton className="h-40 w-full rounded-2xl" />
          <Skeleton className="h-12 w-full rounded-xl" />
        </div>
      ) : q.isError ? (
        <ErrorState onRetry={() => void q.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={Trophy} title={t("live.engage.emptyTitle")} description={t("live.engage.emptyBody")} />
      ) : (
        <>
          {/* Podium: 2 · 1 · 3 */}
          <div className={cn("grid items-end justify-center gap-6", compact ? "grid-cols-3" : "grid-cols-3 rounded-3xl bg-[radial-gradient(60%_80%_at_50%_100%,rgba(252,211,77,0.12),transparent)] px-4 pt-8 pb-4")}>
            {podium.map((r) => (
              <Person key={r.user_id} r={r} p={names[r.user_id]} liveId={side === "creators" ? liveBy.get(r.user_id) : undefined} size={r.rank === 1 ? "podium1" : "podium"} />
            ))}
          </div>
          {items.length > 3 ? (
            <ol className="space-y-0.5">
              {items.slice(3).map((r) => (
                <Person key={r.user_id} r={r} p={names[r.user_id]} liveId={side === "creators" ? liveBy.get(r.user_id) : undefined} size="row" />
              ))}
            </ol>
          ) : null}
          {compact ? (
            <Link href="/app/live/leaderboard" className="block text-center text-sm text-glitch-accent hover:underline">
              {t("live.engage.seeAll")}
            </Link>
          ) : null}
        </>
      )}
    </section>
  );
}

/** /app/live/leaderboard: the live sidebar and the full leaderboard. */
export function LeaderboardPage() {
  return (
    <div className="flex min-h-0 flex-1 gap-6" data-testid="leaderboard-page">
      <LiveSidebar className="hidden shrink-0 py-6 pl-4 lg:flex" />
      <main className="scroll-quiet relative min-h-0 min-w-0 flex-1 overflow-y-auto">
        <div className="mx-auto w-full max-w-3xl px-4 py-6 sm:px-6">
          <LiveLeaderboard />
        </div>
      </main>
    </div>
  );
}
