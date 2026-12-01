"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useMemo, useState } from "react";
import { ChevronLeft, ChevronRight, Radio, WifiOff } from "lucide-react";

import { EmptyState, ErrorState } from "@/components/common/states";
import { FeaturedLive } from "@/components/live/discover/featured-live";
import { LiveCard, LiveThumb, LiveBadge, useTopicLabel } from "@/components/live/discover/live-card";
import { LiveSidebar } from "@/components/live/discover/live-sidebar";
import { LiveLeaderboard } from "@/components/live/leaderboard";
import { UserAvatar } from "@/components/common/user-avatar";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useLiveDiscover } from "@/hooks/live/use-live";
import { useT } from "@/i18n/provider";
import { GAMING_TOPICS, LIVE_CATEGORIES, featured, inCategory, rank, sections, type CategoryId, type Section } from "@/lib/live/discovery";
import type { Broadcast, LiveRefs } from "@/lib/live/types";
import { cn } from "@/lib/utils";

const CHIP = "shrink-0 rounded-full px-3.5 py-1.5 text-sm outline-none transition focus-visible:ring-2 focus-visible:ring-glitch-accent";

/** A horizontal shelf with arrows on wide screens and touch scroll everywhere. */
function Shelf({ children, label }: { children: React.ReactNode; label: string }) {
  const t = useT();
  const [el, setEl] = useState<HTMLUListElement | null>(null);
  const move = (d: number) => el?.scrollBy({ left: d * el.clientWidth * 0.85, behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  return (
    <div className="group/shelf relative">
      <ul ref={setEl} aria-label={label} className="shelf-scroll -mx-1 flex snap-x gap-4 overflow-x-auto px-1 pb-1">
        {children}
      </ul>
      <button type="button" onClick={() => move(-1)} aria-label={t("live.discover.scrollPrev")} className="absolute top-[28%] -left-3 hidden size-9 place-items-center rounded-full bg-glitch-surface-2 text-glitch-text shadow-lg ring-1 ring-glitch-border transition group-hover/shelf:grid hover:bg-glitch-surface">
        <ChevronLeft className="size-4" aria-hidden />
      </button>
      <button type="button" onClick={() => move(1)} aria-label={t("live.discover.scrollNext")} className="absolute top-[28%] -right-3 hidden size-9 place-items-center rounded-full bg-glitch-surface-2 text-glitch-text shadow-lg ring-1 ring-glitch-border transition group-hover/shelf:grid hover:bg-glitch-surface">
        <ChevronRight className="size-4" aria-hidden />
      </button>
    </div>
  );
}

/** Trending: one large lead card and a ranked list beside it. */
function Editorial({ items, refs }: { items: Broadcast[]; refs: LiveRefs }) {
  const t = useT();
  const topicLabel = useTopicLabel();
  const [lead, ...rest] = items;
  return (
    <div className="grid gap-5 lg:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]">
      <LiveCard b={lead} refs={refs} />
      <ol className="space-y-2">
        {rest.slice(0, 5).map((b, k) => {
          const host = refs.profiles[b.host_user_id];
          return (
            <li key={b.id}>
              <Link href={`/app/live/${b.id}`} className="group flex items-center gap-3 rounded-2xl p-2 outline-none transition hover:bg-glitch-surface focus-visible:ring-2 focus-visible:ring-glitch-accent" data-testid="live-card">
                <span className="w-6 shrink-0 text-center font-display text-lg font-semibold text-glitch-muted tabular-nums" aria-label={t("live.discover.rank", { n: k + 2 })}>
                  {k + 2}
                </span>
                <span className="relative aspect-video w-32 shrink-0 overflow-hidden rounded-xl">
                  <LiveThumb b={b} refs={refs} className="absolute inset-0" />
                  <LiveBadge viewers={b.viewers} className="absolute top-1 left-1 scale-90" />
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-semibold text-glitch-text">{b.title}</span>
                  <span className="mt-0.5 flex items-center gap-1.5 text-xs text-glitch-muted">
                    <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="xs" />
                    <span className="truncate">{host?.displayName ?? "…"}</span>
                    {topicLabel(b.topic_key) ? <span className="truncate">· {topicLabel(b.topic_key)}</span> : null}
                  </span>
                </span>
              </Link>
            </li>
          );
        })}
      </ol>
    </div>
  );
}

function SectionView({ s, refs }: { s: Section<Broadcast>; refs: LiveRefs }) {
  const t = useT();
  const title = t(`live.discover.sections.${s.id}`);
  return (
    <section aria-label={title} className="min-w-0 space-y-4" data-testid={`live-section-${s.id}`}>
      <div className="flex items-baseline justify-between gap-3">
        <h2 className="font-display text-xl font-semibold tracking-tight text-glitch-text">{title}</h2>
        <span className="text-xs text-glitch-muted">{t("live.discover.count", { n: s.items.length })}</span>
      </div>
      {s.layout === "editorial" ? (
        <Editorial items={s.items} refs={refs} />
      ) : s.layout === "grid" ? (
        <ul className="grid grid-cols-1 gap-5 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
          {s.items.slice(0, 8).map((b) => (
            <li key={b.id}>
              <LiveCard b={b} refs={refs} />
            </li>
          ))}
        </ul>
      ) : (
        <Shelf label={title}>
          {s.items.map((b) => (
            <li key={b.id} className={cn("shrink-0 snap-start", s.layout === "portrait" ? "w-44 sm:w-52" : "w-[78vw] sm:w-72 xl:w-80")}>
              <LiveCard b={b} refs={refs} variant={s.layout === "portrait" ? "tall" : "wide"} />
            </li>
          ))}
        </Shelf>
      )}
    </section>
  );
}

/**
 * Live Discovery (GL-ADR-044): explore what is live before joining. A
 * collapsible live sidebar, a category bar on the GLITCH topic taxonomy
 * (Gaming goes one level deeper), a featured hero and editorial sections.
 * One request feeds the page; one muted preview plays at most.
 */
export function LiveDiscovery({ embedded = false }: { embedded?: boolean }) {
  const t = useT();
  const q = useLiveDiscover();
  const asked = useSearchParams().get("c");
  const [cat, setCat] = useState<CategoryId>(() => LIVE_CATEGORIES.find((c) => c.id === asked)?.id ?? "for-you");
  const [game, setGame] = useState<string | null>(null);
  const data = q.data;
  const ctx = useMemo(
    () => ({ interests: data?.interests ?? [], following: new Set(data?.following ?? []), now: 0 }),
    [data?.interests, data?.following],
  );
  const refs: LiveRefs = data ?? { profiles: {}, communities: {} };
  const all = useMemo(() => data?.items ?? [], [data?.items]);

  const body = (() => {
    if (q.isPending) {
      return (
        <div className="space-y-8" aria-busy>
          <Skeleton className="h-[22rem] w-full rounded-3xl" />
          <div className="grid grid-cols-1 gap-5 sm:grid-cols-2 xl:grid-cols-4">
            {Array.from({ length: 4 }, (_, k) => (
              <Skeleton key={k} className="aspect-video w-full rounded-2xl" />
            ))}
          </div>
        </div>
      );
    }
    if (q.isError && !data) {
      return <ErrorState onRetry={() => void q.refetch()} />;
    }
    if (all.length === 0) {
      return (
        <EmptyState
          icon={Radio}
          title={t("live.discover.emptyTitle")}
          description={t("live.discover.emptyBody")}
          action={
            <Link href="/app/live/studio" className={buttonVariants()}>
              {t("live.discover.nav.goLive")}
            </Link>
          }
        />
      );
    }
    if (cat === "for-you") {
      return (
        <div className="space-y-12">
          <FeaturedLive items={featured(all, ctx)} refs={refs} />
          {sections(all, ctx).map((s, k) => (
            <div key={s.id} className="space-y-12">
              <SectionView s={s} refs={refs} />
              {/* Today's gift leaderboard after the first section (GL-ADR-046). */}
              {k === 0 ? <LiveLeaderboard compact /> : null}
            </div>
          ))}
        </div>
      );
    }
    let list = rank(
      all.filter((b) => inCategory(b, cat, ctx)),
      ctx,
    );
    if (cat === "gaming" && game) list = list.filter((b) => b.topic_key === game);
    return (
      <div className="space-y-6">
        {list.length > 0 ? <FeaturedLive items={list.slice(0, 3)} refs={refs} /> : null}
        {list.length === 0 ? (
          <EmptyState icon={Radio} title={t("live.discover.emptyCategory")} description={t("live.discover.emptyCategoryBody")} />
        ) : (
          <ul className="grid grid-cols-1 gap-5 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4" data-testid="live-category-grid">
            {list.map((b) => (
              <li key={b.id}>
                <LiveCard b={b} refs={refs} />
              </li>
            ))}
          </ul>
        )}
      </div>
    );
  })();

  return (
    <div className={cn("flex min-h-0 flex-1 gap-6", embedded ? "h-full" : "")} data-testid="live-discovery">
      {embedded ? null : <LiveSidebar onFollowing={() => setCat("following")} className="hidden shrink-0 py-6 pl-4 lg:flex" />}
      <main className="scroll-quiet relative min-h-0 min-w-0 flex-1 overflow-y-auto">
        <div className="mx-auto w-full max-w-[1600px] space-y-6 px-4 py-6 sm:px-6">
          {q.isError && data ? (
            <p className="inline-flex items-center gap-2 rounded-full bg-amber-500/10 px-3 py-1 text-xs text-amber-200" role="status">
              <WifiOff className="size-3.5" aria-hidden /> {t("live.discover.stale")}
            </p>
          ) : null}
          {/* Categories on the GLITCH taxonomy. */}
          <div className="space-y-3">
            <div role="tablist" aria-label={t("live.discover.categories")} className="shelf-scroll -mx-1 flex gap-2 overflow-x-auto px-1" data-testid="live-categories">
              {LIVE_CATEGORIES.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  role="tab"
                  aria-selected={cat === c.id}
                  onClick={() => {
                    setCat(c.id);
                    setGame(null);
                  }}
                  className={cn(CHIP, cat === c.id ? "bg-glitch-text font-semibold text-glitch-bg" : "bg-glitch-surface text-glitch-muted hover:bg-glitch-surface-2 hover:text-glitch-text")}
                  data-testid="live-category"
                  data-category={c.id}
                >
                  {t(`live.discover.cats.${c.id}`)}
                </button>
              ))}
            </div>
            {cat === "gaming" ? (
              <div className="shelf-scroll -mx-1 flex gap-2 overflow-x-auto px-1" role="group" aria-label={t("live.discover.games")}>
                {[null, ...GAMING_TOPICS].map((g) => (
                  <button
                    key={g ?? "all"}
                    type="button"
                    aria-pressed={game === g}
                    onClick={() => setGame(g)}
                    className={cn(CHIP, "py-1 text-xs", game === g ? "bg-glitch-accent/20 text-glitch-text ring-1 ring-glitch-accent/50" : "text-glitch-muted ring-1 ring-glitch-border hover:text-glitch-text")}
                  >
                    {g ? t(`topics.labels.${g}`) : t("live.discover.allGames")}
                  </button>
                ))}
              </div>
            ) : null}
          </div>
          {body}
        </div>
      </main>
    </div>
  );
}
