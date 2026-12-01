"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Crown, Loader2, Target, Trophy, X } from "lucide-react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar } from "@/components/cosmetics/decorations";
import { CoinMark } from "@/components/live/topup-dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useEndGoal, useLiveBoard, useProfileRefs, useSetGoal, type LiveGoal, type Ranked } from "@/hooks/live/use-engagement";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import type { ProfileRef } from "@/lib/community/mappers";
import { cn } from "@/lib/utils";

/** Podium colours: gold, silver, bronze. */
export const PODIUM = ["ring-amber-300 text-amber-200", "ring-slate-300 text-slate-200", "ring-orange-400 text-orange-300"] as const;

/**
 * The live's goal on the stage: title, a progress bar and Coins so far. When
 * it is reached it glows once (no animation with reduced motion).
 */
export function LiveGoalBar({ goal, className }: { goal: LiveGoal; className?: string }) {
  const t = useT();
  const fmt = useFormat();
  const pct = Math.min(100, Math.round((goal.progress_coins / Math.max(1, goal.target_coins)) * 100));
  const [celebrate, setCelebrate] = useState(false);
  const was = useRef(goal.reached);
  useEffect(() => {
    if (goal.reached && !was.current) {
      setCelebrate(true);
      const id = window.setTimeout(() => setCelebrate(false), 2400);
      was.current = true;
      return () => window.clearTimeout(id);
    }
    was.current = goal.reached;
  }, [goal.reached]);
  return (
    <div
      className={cn(
        "rounded-2xl bg-black/55 px-3 py-2 text-white ring-1 ring-white/10 backdrop-blur-md transition",
        goal.reached && "ring-amber-300/70",
        celebrate && "motion-safe:animate-[legendary-in_600ms_ease-out] shadow-[0_0_30px_rgba(252,211,77,0.45)]",
        className,
      )}
      role="status"
      aria-label={t("live.engage.goalAria", { title: goal.title, n: fmt.number(goal.progress_coins), total: fmt.number(goal.target_coins) })}
      data-testid="live-goal"
      data-reached={goal.reached ? "true" : "false"}
    >
      <div className="flex items-center gap-1.5 text-xs">
        <Target className={cn("size-3.5 shrink-0", goal.reached ? "text-amber-300" : "text-rose-300")} aria-hidden />
        <span className="min-w-0 flex-1 truncate font-semibold">{goal.title}</span>
        <span className="inline-flex shrink-0 items-center gap-1 tabular-nums">
          <CoinMark className="size-3 text-[7px]" />
          {fmt.number(goal.progress_coins)}/{fmt.number(goal.target_coins)}
        </span>
      </div>
      <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-white/15" aria-hidden>
        <div
          className={cn("h-full rounded-full transition-[width] duration-700", goal.reached ? "bg-gradient-to-r from-amber-300 to-yellow-200" : "bg-gradient-to-r from-rose-500 to-pink-400")}
          style={{ width: `${pct}%` }}
          data-testid="live-goal-fill"
        />
      </div>
      {goal.reached ? <p className="mt-1 text-[11px] font-semibold text-amber-200">{t("live.engage.goalReached")}</p> : null}
    </div>
  );
}

function SupporterRow({ r, p }: { r: Ranked; p?: ProfileRef }) {
  const fmt = useFormat();
  return (
    <li className="flex items-center gap-2.5 rounded-xl px-2 py-1.5 hover:bg-glitch-surface-2" data-testid="supporter-row">
      <span className={cn("w-5 text-center font-display text-sm font-semibold tabular-nums", r.rank <= 3 ? PODIUM[r.rank - 1].split(" ")[1] : "text-glitch-muted")}>{r.rank}</span>
      <DecoratedAvatar userId={r.user_id} size={32} animate="hover">
        <span className={cn("block rounded-full", r.rank <= 3 && cn("ring-2", PODIUM[r.rank - 1].split(" ")[0]))}>
          <UserAvatar name={p?.displayName ?? "?"} dicebearSeed={p?.avatarSeed ?? null} size="sm" />
        </span>
      </DecoratedAvatar>
      <span className="min-w-0 flex-1 truncate text-sm text-glitch-text">{p?.displayName ?? "…"}</span>
      <span className="inline-flex items-center gap-1 text-xs font-semibold text-glitch-text tabular-nums">
        <CoinMark className="size-3 text-[7px]" />
        {fmt.number(r.coins)}
      </span>
    </li>
  );
}

/**
 * Top supporters of this live: the podium (top 3) at a glance above the
 * chat; "All" opens the top 10. Fed by the live board query.
 */
export function TopSupporters({ broadcastId, className }: { broadcastId: string; className?: string }) {
  const t = useT();
  const fmt = useFormat();
  const board = useLiveBoard(broadcastId);
  const items = board.data?.supporters ?? [];
  const refs = useProfileRefs(items.map((x) => x.user_id));
  const [open, setOpen] = useState(false);
  if (items.length === 0) return null;
  const names = refs.data ?? {};
  return (
    <section className={cn("relative rounded-2xl border border-glitch-border bg-glitch-surface px-3 py-2", className)} aria-label={t("live.engage.topTitle")} data-testid="top-supporters">
      <div className="flex items-center gap-2">
        <Trophy className="size-4 shrink-0 text-amber-300" aria-hidden />
        <h2 className="text-xs font-semibold text-glitch-text">{t("live.engage.topTitle")}</h2>
        <ol className="ml-auto flex -space-x-1.5" aria-label={t("live.engage.podium")}>
          {items.slice(0, 3).map((r) => {
            const p = names[r.user_id];
            return (
              <li key={r.user_id} className="relative" title={`${p?.displayName ?? "…"} · ${fmt.number(r.coins)}`}>
                {r.rank === 1 ? <Crown className="absolute -top-2 left-1/2 z-10 size-3 -translate-x-1/2 text-amber-300" aria-hidden /> : null}
                <span className={cn("block rounded-full bg-glitch-surface ring-2", PODIUM[r.rank - 1].split(" ")[0])}>
                  <UserAvatar name={p?.displayName ?? "?"} dicebearSeed={p?.avatarSeed ?? null} size="xs" />
                </span>
              </li>
            );
          })}
        </ol>
        <button
          type="button"
          onClick={() => setOpen((x) => !x)}
          aria-expanded={open}
          className="rounded-full px-2 py-0.5 text-[11px] text-glitch-accent outline-none hover:bg-glitch-accent/10 focus-visible:ring-2 focus-visible:ring-glitch-accent"
          data-testid="top-supporters-open"
        >
          {t("live.engage.all")}
        </button>
      </div>
      {open ? (
        <div className="absolute inset-x-0 top-full z-30 mt-1 rounded-2xl border border-glitch-border bg-glitch-surface p-2 shadow-2xl" data-testid="top-supporters-list">
          <div className="mb-1 flex items-center justify-between px-1">
            <p className="text-xs font-semibold text-glitch-text">{t("live.engage.topTitle")}</p>
            <button type="button" onClick={() => setOpen(false)} aria-label={t("live.engage.close")} className="grid size-6 place-items-center rounded text-glitch-muted hover:text-glitch-text">
              <X className="size-3.5" aria-hidden />
            </button>
          </div>
          <ol className="space-y-0.5">
            {items.map((r) => (
              <SupporterRow key={r.user_id} r={r} p={names[r.user_id]} />
            ))}
          </ol>
        </div>
      ) : null}
    </section>
  );
}

/** Studio: the host sets, replaces or ends the live's gift goal. */
export function GoalEditor({ broadcastId, live }: { broadcastId: string; live: boolean }) {
  const t = useT();
  const board = useLiveBoard(broadcastId);
  const set = useSetGoal(broadcastId);
  const end = useEndGoal(broadcastId);
  const [title, setTitle] = useState("");
  const [target, setTarget] = useState("");
  const goal = board.data?.goal ?? null;
  const n = Number(target);
  const valid = title.trim().length > 0 && title.trim().length <= 60 && Number.isInteger(n) && n >= 1 && n <= 10_000_000;
  return (
    <section className="space-y-3 rounded-2xl border border-glitch-border bg-glitch-surface p-4" data-testid="goal-editor">
      <h3 className="flex items-center gap-2 text-sm font-semibold text-glitch-text">
        <Target className="size-4 text-rose-400" aria-hidden /> {t("live.engage.goalTitle")}
      </h3>
      {goal ? <LiveGoalBar goal={goal} className="bg-glitch-bg/80" /> : <p className="text-xs text-glitch-muted">{t("live.engage.noGoal")}</p>}
      <form
        className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_8rem_auto]"
        onSubmit={(e) => {
          e.preventDefault();
          if (!valid) return;
          set.mutate(
            { title: title.trim(), target_coins: n },
            {
              onSuccess: () => {
                setTitle("");
                setTarget("");
                toast.success(t("live.engage.goalSet"));
              },
              onError: (err) => toast.error(err instanceof BffError && err.code === "not_live" ? t("live.engage.goalNotLive") : t("live.engage.goalFailed")),
            },
          );
        }}
      >
        <div className="space-y-1">
          <Label htmlFor="goal-title" className="text-xs">
            {t("live.engage.goalName")}
          </Label>
          <Input id="goal-title" value={title} maxLength={60} placeholder={t("live.engage.goalPlaceholder")} onChange={(e) => setTitle(e.target.value)} disabled={!live} />
        </div>
        <div className="space-y-1">
          <Label htmlFor="goal-target" className="text-xs">
            {t("live.engage.goalTarget")}
          </Label>
          <Input id="goal-target" inputMode="numeric" value={target} onChange={(e) => setTarget(e.target.value.replace(/\D/g, "").slice(0, 8))} disabled={!live} />
        </div>
        <div className="flex items-end gap-2">
          <Button type="submit" disabled={!live || !valid || set.isPending} data-testid="goal-save">
            {set.isPending ? <Loader2 className="motion-safe:animate-spin" aria-hidden /> : null}
            {goal ? t("live.engage.goalReplace") : t("live.engage.goalStart")}
          </Button>
          {goal ? (
            <Button type="button" variant="ghost" disabled={end.isPending} onClick={() => end.mutate(undefined, { onError: () => toast.error(t("live.engage.goalFailed")) })} data-testid="goal-end">
              {t("live.engage.goalEnd")}
            </Button>
          ) : null}
        </div>
      </form>
      {!live ? <p className="text-[11px] text-glitch-muted">{t("live.engage.goalNotLive")}</p> : null}
    </section>
  );
}

/** A link row to the full leaderboard (Discovery, sidebar). */
export function LeaderboardLink({ className }: { className?: string }) {
  const t = useT();
  return (
    <Link href="/app/live/leaderboard" className={cn("inline-flex items-center gap-1.5 text-sm text-glitch-accent hover:underline", className)}>
      <Trophy className="size-4" aria-hidden /> {t("live.engage.leaderboard")}
    </Link>
  );
}
