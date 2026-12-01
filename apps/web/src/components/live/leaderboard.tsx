"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ArrowDown, ArrowUp, Crown, Gift, Radio, Sparkles, Trophy } from "lucide-react";

import { EmptyState, ErrorState } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar } from "@/components/cosmetics/decorations";
import { LiveSidebar } from "@/components/live/discover/live-sidebar";
import { PODIUM } from "@/components/live/engagement";
import { CoinMark } from "@/components/live/topup-dialog";
import { Skeleton } from "@/components/ui/skeleton";
import {
  useLeaderboard,
  useLeaderboardHall,
  useLeaderboardTitles,
  useProfileRefs,
  type HallPeriod,
  type LeaderPeriod,
  type LeaderSide,
  type MyRank,
  type Ranked,
  type Winner,
} from "@/hooks/live/use-engagement";
import { useLiveDiscover } from "@/hooks/live/use-live";
import { useAppSession } from "@/hooks/use-app-session";
import { useFormat, useT } from "@/i18n/provider";
import type { ProfileRef } from "@/lib/community/mappers";
import { cn } from "@/lib/utils";

const TAB = "rounded-full px-3.5 py-1.5 text-sm outline-none transition focus-visible:ring-2 focus-visible:ring-glitch-accent";
const VN = "Asia/Ho_Chi_Minh";
const PERIODS: LeaderPeriod[] = ["day", "week", "month", "all"];

/** "Ends in 5h 12m" for the current window (none for all time). */
function useEndsIn(to: string | undefined, period: LeaderPeriod): string {
  const t = useT();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(id);
  }, []);
  if (!to || period === "all") return "";
  const ms = Math.max(0, Date.parse(to) - now);
  const d = Math.floor(ms / 86_400_000);
  const h = Math.floor((ms % 86_400_000) / 3_600_000);
  const m = Math.floor((ms % 3_600_000) / 60_000);
  return t("live.engage.endsIn", { time: d > 0 ? `${d}d ${h}h` : `${h}h ${m}m` });
}

function Tabs<T extends string>({ value, options, onChange, label, labelOf, testid }: { value: T; options: T[]; onChange: (v: T) => void; label: string; labelOf: (v: T) => string; testid: string }) {
  return (
    <div role="tablist" aria-label={label} className="flex gap-1 rounded-full bg-glitch-surface-2 p-1">
      {options.map((x) => (
        <button key={x} type="button" role="tab" aria-selected={value === x} onClick={() => onChange(x)} className={cn(TAB, "py-1", value === x ? "bg-glitch-text font-semibold text-glitch-bg" : "text-glitch-muted hover:text-glitch-text")} data-testid={`${testid}-${x}`}>
          {labelOf(x)}
        </button>
      ))}
    </div>
  );
}

/** Place change against the previous window: ↑3, ↓1, or "new". */
function RankDelta({ r, show }: { r: Ranked; show: boolean }) {
  const t = useT();
  if (!show || r.prev_rank === undefined) return null;
  if (!r.prev_rank) {
    return (
      <span className="inline-flex items-center rounded-full bg-sky-400/10 px-1.5 text-[10px] font-semibold text-sky-300" title={t("live.engage.rankNew")} data-testid="rank-delta" data-delta="new">
        <Sparkles className="size-3" aria-hidden />
        <span className="sr-only">{t("live.engage.rankNew")}</span>
      </span>
    );
  }
  const d = r.prev_rank - r.rank;
  if (d === 0) return null;
  const up = d > 0;
  const label = t(up ? "live.engage.rankUp" : "live.engage.rankDown", { n: Math.abs(d) });
  return (
    <span className={cn("inline-flex items-center gap-0.5 text-[11px] font-semibold tabular-nums", up ? "text-emerald-300" : "text-rose-300")} title={label} data-testid="rank-delta" data-delta={d}>
      {up ? <ArrowUp className="size-3" aria-hidden /> : <ArrowDown className="size-3" aria-hidden />}
      {Math.abs(d)}
      <span className="sr-only">{label}</span>
    </span>
  );
}

/** The latest win of a person, as a small badge ("#1 of the week"). */
function TitleBadge({ win }: { win?: Winner }) {
  const t = useT();
  if (!win) return null;
  return (
    <span className={cn("inline-flex shrink-0 items-center gap-1 rounded-full px-1.5 py-px text-[10px] font-semibold ring-1", win.rank === 1 ? "bg-amber-400/10 text-amber-200 ring-amber-400/40" : "bg-glitch-surface-2 text-glitch-muted ring-glitch-border")} data-testid="leader-title">
      <Trophy className="size-3" aria-hidden />
      {t("live.engage.title", { rank: win.rank, period: t(`live.engage.titlePeriod.${win.period}`) })}
    </span>
  );
}

type PersonProps = { r: Ranked; p?: ProfileRef; liveId?: string; win?: Winner; delta: boolean; me: boolean };

function Avatar({ r, p, px }: { r: Ranked; p?: ProfileRef; px: 80 | 56 | 32 }) {
  const ring = r.rank <= 3 ? PODIUM[r.rank - 1] : "";
  return (
    <DecoratedAvatar userId={r.user_id} size={px} animate={px === 32 ? "hover" : "always"}>
      <span className={cn("block rounded-full", r.rank <= 3 && cn("ring-[3px]", ring.split(" ")[0]))}>
        <UserAvatar name={p?.displayName ?? "?"} dicebearSeed={p?.avatarSeed ?? null} size={px === 80 ? "xl" : px === 56 ? "lg" : "sm"} />
      </span>
    </DecoratedAvatar>
  );
}

function Coins({ n }: { n: number }) {
  const fmt = useFormat();
  return (
    <span className="inline-flex items-center gap-1 font-semibold text-glitch-text tabular-nums">
      <CoinMark className="size-3.5 text-[8px]" />
      {fmt.number(n)}
    </span>
  );
}

function Name({ p, me }: { p?: ProfileRef; me: boolean }) {
  const t = useT();
  const label = p?.displayName ?? "…";
  const body = (
    <>
      {label}
      {me ? <span className="ml-1 text-xs font-normal text-glitch-accent">({t("live.engage.me")})</span> : null}
    </>
  );
  return p?.handle ? (
    <Link href={`/app/u/${p.handle}`} className="truncate hover:underline focus-visible:underline focus-visible:outline-none">
      {body}
    </Link>
  ) : (
    <span className="truncate">{body}</span>
  );
}

function LiveBadge({ liveId }: { liveId?: string }) {
  const t = useT();
  if (!liveId) return null;
  return (
    <Link href={`/app/live/${liveId}`} className="inline-flex items-center gap-1 rounded-full bg-glitch-danger px-2 py-0.5 text-[10px] font-bold text-white">
      <Radio className="size-3" aria-hidden /> {t("live.state.LIVE")}
    </Link>
  );
}

function PodiumSpot({ r, p, liveId, win, delta, me }: PersonProps) {
  const ring = PODIUM[r.rank - 1];
  return (
    <div className={cn("flex flex-col items-center gap-2 text-center", r.rank === 1 ? "order-2" : r.rank === 2 ? "order-1" : "order-3")} data-testid="leader-podium" data-rank={r.rank}>
      <div className="relative">
        {r.rank === 1 ? <Crown className="absolute -top-5 left-1/2 z-10 size-5 -translate-x-1/2 text-amber-300" aria-hidden /> : null}
        <Avatar r={r} p={p} px={r.rank === 1 ? 80 : 56} />
        <span className={cn("absolute -bottom-1 left-1/2 z-10 grid size-6 -translate-x-1/2 place-items-center rounded-full bg-glitch-bg text-xs font-bold ring-2", ring)}>{r.rank}</span>
      </div>
      <p className={cn("mt-1 flex max-w-36 items-center gap-1 text-sm font-semibold text-glitch-text", me && "text-glitch-accent")}>
        <Name p={p} me={me} />
      </p>
      <span className="flex items-center gap-1.5">
        <Coins n={r.coins} />
        <RankDelta r={r} show={delta} />
      </span>
      <TitleBadge win={win} />
      <LiveBadge liveId={liveId} />
    </div>
  );
}

function EmptySpot({ rank }: { rank: 1 | 2 | 3 }) {
  const t = useT();
  return (
    <div className={cn("flex flex-col items-center gap-2 text-center opacity-60", rank === 1 ? "order-2" : rank === 2 ? "order-1" : "order-3")} data-testid="leader-podium-empty" data-rank={rank}>
      <div className={cn("grid place-items-center rounded-full border-2 border-dashed border-glitch-border text-glitch-muted", rank === 1 ? "size-20" : "size-14")}>
        <span className="font-display text-lg font-semibold">{rank}</span>
      </div>
      <p className="text-xs text-glitch-muted">{t("live.engage.emptySpot")}</p>
    </div>
  );
}

function Row({ r, p, liveId, win, delta, me }: PersonProps) {
  const t = useT();
  const fmt = useFormat();
  return (
    <li className={cn("flex items-center gap-3 rounded-xl px-3 py-2 hover:bg-glitch-surface-2", me && "bg-glitch-accent/10 ring-1 ring-glitch-accent/30")} data-testid="leader-row" data-me={me || undefined}>
      <span className="w-7 text-center font-display text-sm font-semibold text-glitch-muted tabular-nums">{r.rank}</span>
      <Avatar r={r} p={p} px={32} />
      <span className="min-w-0 flex-1">
        <span className="flex min-w-0 items-center gap-2 text-sm font-medium text-glitch-text">
          <Name p={p} me={me} />
          <TitleBadge win={win} />
        </span>
        <span className="text-xs text-glitch-muted">{t("live.engage.giftsCount", { n: fmt.number(r.gifts) })}</span>
      </span>
      <RankDelta r={r} show={delta} />
      <LiveBadge liveId={liveId} />
      <Coins n={r.coins} />
    </li>
  );
}

/** The caller's own place, always visible: rank, Coins and what it takes to climb. */
function MyRankBar({ me, side }: { me: MyRank; side: LeaderSide }) {
  const t = useT();
  const fmt = useFormat();
  const text = !me.rank
    ? t(side === "creators" ? "live.engage.myNoneCreators" : "live.engage.myNone")
    : me.rank === 1
      ? t("live.engage.topSpot")
      : t("live.engage.toNext", { coins: fmt.number(me.to_next), rank: me.rank - 1 });
  return (
    <div className="sticky bottom-3 z-10 flex items-center gap-3 rounded-2xl border border-glitch-accent/30 bg-glitch-surface/95 px-4 py-3 shadow-lg backdrop-blur" data-testid="leader-me" data-rank={me.rank}>
      <span className="grid size-9 shrink-0 place-items-center rounded-full bg-glitch-accent/15 font-display text-sm font-bold text-glitch-accent tabular-nums">
        {me.rank ? (me.beyond ? `${fmt.number(me.rank)}+` : `#${me.rank}`) : "–"}
      </span>
      <span className="min-w-0 flex-1">
        {me.rank ? (
          <span className="block text-sm font-semibold text-glitch-text">
            {t(me.beyond ? "live.engage.myRankBeyond" : "live.engage.myRank", { rank: fmt.number(me.rank) })}
          </span>
        ) : null}
        <span className="block text-xs text-glitch-muted">{text}</span>
      </span>
      {me.rank ? <Coins n={me.coins} /> : <Gift className="size-4 text-glitch-muted" aria-hidden />}
    </div>
  );
}

/** Hall of Fame: top 3 of the latest finished days, weeks or months, with rewards. */
function HallOfFame({ side }: { side: LeaderSide }) {
  const t = useT();
  const fmt = useFormat();
  const [period, setPeriod] = useState<HallPeriod>("week");
  const q = useLeaderboardHall(period, side);
  const items = q.data?.items ?? [];
  const refs = useProfileRefs(items.map((x) => x.user_id));
  const windows = [...new Set(items.map((x) => x.window_start))];
  const rewards = q.data?.rewards;
  const label = (iso: string) =>
    t(`live.engage.windowOf.${period}`, {
      date: fmt.date(iso, period === "month" ? { month: "long", year: "numeric", timeZone: VN } : { day: "numeric", month: "short", timeZone: VN }),
    });
  return (
    <section className="space-y-4 rounded-3xl border border-glitch-border bg-glitch-surface p-5" aria-labelledby="hall-title" data-testid="leader-hall">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 id="hall-title" className="flex items-center gap-2 font-display text-xl font-semibold text-glitch-text">
            <Crown className="size-5 text-amber-300" aria-hidden /> {t("live.engage.hall")}
          </h2>
          <p className="mt-1 text-sm text-glitch-muted">{t("live.engage.hallBody")}</p>
        </div>
        <Tabs value={period} options={["day", "week", "month"] as HallPeriod[]} onChange={setPeriod} label={t("live.engage.period")} labelOf={(x) => t(`live.engage.hallPeriods.${x}`)} testid="hall-period" />
      </div>
      {q.isPending ? (
        <Skeleton className="h-28 w-full rounded-2xl" />
      ) : q.isError ? (
        <ErrorState compact onRetry={() => void q.refetch()} />
      ) : windows.length === 0 ? (
        <p className="rounded-2xl bg-glitch-surface-2 px-4 py-6 text-center text-sm text-glitch-muted">{t("live.engage.hallEmpty")}</p>
      ) : (
        <ul className="space-y-3">
          {windows.map((w) => (
            <li key={w} className="rounded-2xl bg-glitch-surface-2 px-4 py-3" data-testid="hall-window">
              <p className="mb-2 text-xs font-semibold tracking-wide text-glitch-muted uppercase">{label(w)}</p>
              <ol className="grid gap-2 sm:grid-cols-3">
                {items
                  .filter((x) => x.window_start === w)
                  .map((x) => (
                    <li key={x.rank} className="flex min-w-0 items-center gap-2">
                      <span className={cn("grid size-6 shrink-0 place-items-center rounded-full bg-glitch-bg text-xs font-bold ring-2", PODIUM[x.rank - 1])}>{x.rank}</span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-medium text-glitch-text">
                          <Name p={refs.data?.[x.user_id]} me={false} />
                        </span>
                        <span className="flex items-center gap-2 text-xs">
                          <span className="inline-flex items-center gap-1 text-glitch-muted tabular-nums">
                            <CoinMark className="size-3 text-[7px]" />
                            {fmt.number(x.coins)}
                          </span>
                          {x.reward_coins > 0 ? <span className="font-semibold text-emerald-300">{t("live.engage.reward", { coins: fmt.number(x.reward_coins) })}</span> : null}
                        </span>
                      </span>
                    </li>
                  ))}
              </ol>
            </li>
          ))}
        </ul>
      )}
      {rewards ? (
        <p className="flex items-start gap-2 text-xs text-glitch-muted" data-testid="leader-rewards">
          <Gift className="mt-0.5 size-3.5 shrink-0 text-amber-300" aria-hidden />
          <span>
            <span className="font-semibold text-glitch-text">{t("live.engage.rewardsTitle")}.</span>{" "}
            {t("live.engage.rewardsBody", {
              w1: fmt.number(rewards.week[0]), w2: fmt.number(rewards.week[1]), w3: fmt.number(rewards.week[2]),
              m1: fmt.number(rewards.month[0]), m2: fmt.number(rewards.month[1]), m3: fmt.number(rewards.month[2]),
            })}
          </span>
        </p>
      ) : null}
    </section>
  );
}

/**
 * Gift leaderboards (GL-ADR-046/047): creators by Coins received and
 * supporters by Coins sent, for the Vietnam day, week (from Monday) and month
 * or all time. Three podium spots (empty ones shown), place changes against
 * the previous period, winners' badges, and the caller's own place.
 */
export function LiveLeaderboard({ compact = false }: { compact?: boolean }) {
  const t = useT();
  const myId = useAppSession().data?.userId;
  const [period, setPeriod] = useState<LeaderPeriod>("day");
  const [side, setSide] = useState<LeaderSide>("creators");
  // An open full page follows new gifts within seconds; the widget is calmer.
  const q = useLeaderboard(period, side, compact ? 5 : 50, compact ? 60_000 : 5_000);
  const items = q.data?.items ?? [];
  const refs = useProfileRefs(items.map((x) => x.user_id));
  const names = refs.data ?? {};
  const titles = useLeaderboardTitles(compact ? [] : items.map((x) => x.user_id));
  // Each person's most prestigious recent title: month over week over day, then the better place.
  const weight = (w: Winner) => ({ month: 300, week: 200, day: 100 })[w.period] - w.rank;
  const winOf = new Map<string, Winner>();
  for (const w of titles.data ?? []) {
    const cur = winOf.get(w.user_id);
    if (!cur || weight(w) > weight(cur)) winOf.set(w.user_id, w);
  }
  const discover = useLiveDiscover();
  const liveBy = new Map((discover.data?.items ?? []).map((b) => [b.host_user_id, b.id]));
  const endsIn = useEndsIn(q.data?.to, period);
  const delta = period !== "all";
  const props = (r: Ranked): PersonProps => ({
    r, p: names[r.user_id], liveId: side === "creators" ? liveBy.get(r.user_id) : undefined, win: winOf.get(r.user_id), delta, me: r.user_id === myId,
  });

  return (
    <div className="space-y-6">
      <section className={cn("space-y-5", compact && "rounded-3xl border border-glitch-border bg-glitch-surface p-5")} aria-label={t("live.engage.leaderboard")} data-testid="live-leaderboard">
        <div className="flex flex-wrap items-center justify-between gap-3">
          {compact ? (
            <h2 className="flex items-center gap-2 font-display text-xl font-semibold tracking-tight text-glitch-text">
              <Trophy className="size-5 text-amber-300" aria-hidden /> {t("live.engage.leaderboard")}
            </h2>
          ) : (
            <h1 className="flex items-center gap-2 font-display text-2xl font-semibold tracking-tight text-glitch-text">
              <Trophy className="size-5 text-amber-300" aria-hidden /> {t("live.engage.leaderboard")}
            </h1>
          )}
          <span className="flex items-center gap-3 text-xs text-glitch-muted">
            {!compact ? (
              <span className="inline-flex items-center gap-1.5" data-testid="leader-live">
                <span className="size-1.5 animate-pulse rounded-full bg-emerald-400 motion-reduce:animate-none" aria-hidden />
                {t("live.engage.live")}
              </span>
            ) : null}
            {endsIn ? <span>{endsIn}</span> : null}
          </span>
        </div>
        <div className="flex flex-wrap gap-2">
          <Tabs value={period} options={compact ? (["day", "week"] as LeaderPeriod[]) : PERIODS} onChange={setPeriod} label={t("live.engage.period")} labelOf={(x) => t(`live.engage.periods.${x}`)} testid="leader-period" />
          <Tabs value={side} options={["creators", "supporters"] as LeaderSide[]} onChange={setSide} label={t("live.engage.side")} labelOf={(x) => t(`live.engage.sides.${x}`)} testid="leader-side" />
        </div>
        {q.isPending ? (
          <div className="space-y-2">
            <Skeleton className="h-40 w-full rounded-2xl" />
            <Skeleton className="h-12 w-full rounded-xl" />
          </div>
        ) : q.isError && !q.data ? (
          <ErrorState onRetry={() => void q.refetch()} />
        ) : items.length === 0 ? (
          <EmptyState icon={Trophy} title={t("live.engage.emptyTitle")} description={t("live.engage.emptyBody")} />
        ) : (
          <>
            {/* Podium 2 · 1 · 3, always three spots. */}
            <div className={cn("grid grid-cols-3 items-end justify-items-center gap-4 sm:gap-6", !compact && "rounded-3xl bg-[radial-gradient(60%_80%_at_50%_100%,rgba(252,211,77,0.12),transparent)] px-4 pt-8 pb-4")}>
              {([1, 2, 3] as const).map((n) => (items[n - 1] ? <PodiumSpot key={items[n - 1].user_id} {...props(items[n - 1])} /> : <EmptySpot key={`empty-${n}`} rank={n} />))}
            </div>
            {items.length > 3 ? (
              <ol className="space-y-0.5">
                {items.slice(3).map((r) => (
                  <Row key={r.user_id} {...props(r)} />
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
        {!compact && q.data?.me ? <MyRankBar me={q.data.me} side={side} /> : null}
      </section>
      {!compact ? <HallOfFame side={side} /> : null}
    </div>
  );
}

/** /app/live/leaderboard: the live sidebar, the full leaderboard and the Hall of Fame. */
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
