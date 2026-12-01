"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { useMemo, useState, type CSSProperties } from "react";
import { Activity, Compass, Gem, Globe2, Headphones, Layers, MessagesSquare, Plus, Radar, Rocket, Search, Sparkles, Sprout } from "lucide-react";

import { DiscussionList } from "@/components/discovery/activity";
import { CommunityRow, CommunityTile, FeatureCard } from "@/components/discovery/community-cards";
import { DropInPanel, RadarPanel } from "@/components/discovery/intents";
import { DegradedNote, Section, SectionHeader, SectionSkeleton, Shelf } from "@/components/discovery/primitives";
import { PulseViz } from "@/components/discovery/pulse";
import { ErrorState } from "@/components/common/states";
import { GlintShelf } from "@/components/glints/glint-shelf";
import { LiveShelf } from "@/components/live/live-now";
import { InviteCodeForm } from "@/components/community/invite-code-form";
import { buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useMotionBudget } from "@/hooks/use-motion-budget";
import { INTL_TAG } from "@/i18n/config";
import { useFormat, useLocale, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";
import type { DiscoverPayload, TopicPulse } from "@/lib/discovery/types";
import { artFor, catVar, CATEGORIES, topicsByCategory } from "@/lib/discovery/visual";
import { cn } from "@/lib/utils";

/** Display name of a language code in the viewer's locale ("mul" = multilingual). */
export function useLanguageName() {
  const t = useT();
  const tag = INTL_TAG[useLocale()];
  return (code: string) => {
    if (code === "mul") return t("discovery.multilingual");
    try {
      return new Intl.DisplayNames([tag], { type: "language" }).of(code) ?? code;
    } catch {
      return code;
    }
  };
}

export function TopicWorlds({ pulse }: { pulse?: TopicPulse[] }) {
  const t = useT();
  const fmt = useFormat();
  const counts = useMemo(() => new Map((pulse ?? []).map((p) => [p.topicKey, p.communities])), [pulse]);
  const groups = useMemo(() => topicsByCategory(), []);
  const [cat, setCat] = useState<string>(CATEGORIES[0]);
  return (
    <div className="space-y-4">
      <div role="tablist" aria-label={t("discovery.topicWorlds")} className="shelf-scroll -mx-4 flex gap-2 overflow-x-auto px-4 sm:mx-0 sm:flex-wrap sm:px-0">
        {CATEGORIES.map((c) => (
          <button
            key={c}
            type="button"
            role="tab"
            aria-selected={cat === c}
            onClick={() => setCat(c)}
            style={{ "--cat": catVar(c) } as CSSProperties}
            className={cn(
              "shrink-0 rounded-full px-3.5 py-1.5 text-sm font-medium ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
              cat === c ? "bg-[color-mix(in_oklab,var(--cat)_22%,var(--glitch-surface))] text-glitch-text ring-[var(--cat)]" : "bg-glitch-surface text-glitch-muted ring-glitch-border hover:text-glitch-text",
            )}
          >
            {t(`topics.groups.${c}`)}
          </button>
        ))}
      </div>
      <ul role="tabpanel" className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-6">
        {(groups[cat] ?? []).filter((k) => k.includes(".")).map((k) => {
          const art = artFor(k);
          const n = counts.get(k) ?? 0;
          return (
            <li key={k}>
              <Link
                href={`/app/discover/topics/${k}`}
                className="group relative isolate flex aspect-[4/5] flex-col justify-end overflow-hidden rounded-2xl p-3 ring-1 ring-glitch-border/60 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
              >
                {art ? (
                  // eslint-disable-next-line @next/next/no-img-element -- static licensed topic art
                  <img src={art} alt="" loading="lazy" className="absolute inset-0 -z-10 size-full object-cover transition duration-700 motion-safe:group-hover:scale-105" />
                ) : null}
                <span className="absolute inset-0 -z-10 bg-linear-to-t from-black/85 via-black/30 to-transparent" aria-hidden />
                <span className="font-display text-sm leading-tight font-semibold text-white sm:text-base">{t(`topics.labels.${k}`)}</span>
                <span className="mt-0.5 text-[11px] text-white/75">
                  {n > 0 ? t("discovery.communitiesCount", { count: n, n: fmt.number(n) }) : t("discovery.noCommunitiesYet")}
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/**
 * Discover hub (GL-ADR-033): a living map of public GLITCH. Every number is
 * computed by the Community discovery scorer from real activity; sections
 * without data are not shown.
 */
export function DiscoverHub() {
  const t = useT();
  const router = useRouter();
  const motion = useMotionBudget();
  const langName = useLanguageName();
  const [query, setQuery] = useState("");
  const q = useQuery({
    queryKey: bffKeys.discover,
    queryFn: ({ signal }) => bffFetch<DiscoverPayload>("/api/bff/discover", { signal }),
    staleTime: 60_000,
  });
  const d = q.data;
  const joined = useMemo(() => new Set(d?.joinedIds ?? []), [d?.joinedIds]);

  return (
    <main data-motion={motion} className="relative min-w-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-[1600px] space-y-14 px-4 py-6 sm:px-6 lg:px-10 lg:py-10">
        <header className="relative overflow-hidden rounded-3xl bg-glitch-surface px-5 py-8 ring-1 ring-glitch-border/60 sm:px-10 sm:py-12">
          <div
            className="pointer-events-none absolute inset-0 bg-[radial-gradient(60%_90%_at_90%_10%,color-mix(in_oklab,var(--cat-gaming)_28%,transparent),transparent_60%),radial-gradient(50%_80%_at_10%_100%,color-mix(in_oklab,var(--cat-technology)_25%,transparent),transparent_60%)]"
            aria-hidden
          />
          <div className="relative grid gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)] lg:items-end">
            <div className="max-w-xl">
              <p className="flex items-center gap-2 text-sm font-medium text-glitch-accent">
                <Compass className="size-4" aria-hidden /> {t("discover.eyebrow")}
              </p>
              <h1 className="mt-3 font-display text-3xl leading-[1.1] font-bold tracking-tight text-glitch-text sm:text-5xl">{t("discovery.hubTitle")}</h1>
              <p className="mt-3 text-base text-glitch-muted sm:text-lg">{t("discovery.hubSubtitle")}</p>
              <form
                role="search"
                className="mt-6 flex gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  router.push(`/app/discover/communities${query.trim() ? `?q=${encodeURIComponent(query.trim())}` : ""}`);
                }}
              >
                <div className="relative min-w-0 flex-1">
                  <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-glitch-muted" aria-hidden />
                  <Input
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder={t("discover.search")}
                    aria-label={t("discover.search")}
                    className="h-11 border-glitch-border bg-glitch-bg/60 pl-9"
                  />
                </div>
                <Link href="/app/discover/create" className={cn(buttonVariants(), "h-11 gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}>
                  <Plus className="size-4" aria-hidden />
                  <span className="hidden sm:inline">{t("discover.create")}</span>
                  <span className="sr-only sm:hidden">{t("discover.create")}</span>
                </Link>
              </form>
              <InviteCodeForm />
            </div>
            <div>
              <p id="radar-title" className="mb-3 flex items-center gap-2 text-sm font-semibold text-glitch-text">
                <Radar className="size-4 text-glitch-accent" aria-hidden /> {t("discovery.radarTitle")}
              </p>
              <RadarPanel joined={joined} />
            </div>
          </div>
        </header>

        {q.isPending ? (
          <div className="space-y-12">
            <SectionSkeleton tall />
            <SectionSkeleton />
          </div>
        ) : q.isError ? (
          <ErrorState title={t("discovery.loadFailed")} description={t("states.errorBody")} onRetry={() => void q.refetch()} />
        ) : d ? (
          <>
            <DegradedNote sources={d.degraded} onRetry={() => void q.refetch()} />

            {d.featured ? (
              <Section id="disc-featured">
                <SectionHeader id="disc-featured" icon={Sparkles} title={t("discovery.featured")} subtitle={t("discovery.featuredSub")} />
                <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-4 lg:grid-rows-2">
                  {d.featured.map((c, i) => (
                    <FeatureCard
                      key={c.id}
                      c={c}
                      joined={joined.has(c.id)}
                      priority={i === 0}
                      className={cn(i === 0 ? "md:col-span-2 lg:row-span-2 lg:min-h-[28rem]" : "min-h-56", i > 2 && "max-md:hidden", i > 4 && "lg:hidden")}
                    />
                  ))}
                </div>
              </Section>
            ) : null}

            {d.forYou ? (
              <Section id="disc-foryou">
                <SectionHeader
                  id="disc-foryou"
                  icon={Compass}
                  title={t("discovery.forYou")}
                  subtitle={d.interests.length ? t("discovery.forYouSub") : t("discovery.recommendedNoInterests")}
                  href="/app/discover/communities"
                />
                <Shelf label={t("discovery.forYou")}>
                  {d.forYou.map((c) => (
                    <CommunityTile key={c.id} c={c} joined={joined.has(c.id)} />
                  ))}
                </Shelf>
              </Section>
            ) : null}

            {d.live ? (
              <Section id="disc-live">
                <SectionHeader id="disc-live" icon={Headphones} title={t("discovery.liveNow")} subtitle={t("discovery.liveNowSub")} />
                <DropInPanel rooms={d.live} />
              </Section>
            ) : null}

            <LiveShelf id="disc-live-now" />
            <GlintShelf id="disc-glints" />

            {d.pulse ? (
              <Section id="disc-pulse">
                <SectionHeader id="disc-pulse" icon={Activity} title={t("discovery.pulseTitle")} subtitle={t("discovery.pulseSub")} />
                <PulseViz topics={d.pulse} />
              </Section>
            ) : null}

            {d.discussions || d.rising ? (
              <div className="grid gap-12 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
                {d.discussions ? (
                  <Section id="disc-discussions">
                    <SectionHeader id="disc-discussions" icon={MessagesSquare} title={t("discovery.trendingDiscussions")} subtitle={t("discovery.publicThreadsNote")} />
                    <DiscussionList items={d.discussions} />
                  </Section>
                ) : null}
                {d.rising ? (
                  <Section id="disc-rising">
                    <SectionHeader id="disc-rising" icon={Rocket} title={t("discovery.rising")} subtitle={t("discovery.risingSub")} />
                    <ol className="rounded-2xl bg-glitch-surface/60 p-2 ring-1 ring-glitch-border/60">
                      {d.rising.slice(0, 8).map((c, i) => (
                        <li key={c.id}>
                          <CommunityRow c={c} joined={joined.has(c.id)} rank={i + 1} />
                        </li>
                      ))}
                    </ol>
                  </Section>
                ) : null}
              </div>
            ) : null}

            {d.gems ? (
              <Section id="disc-gems">
                <SectionHeader id="disc-gems" icon={Gem} title={t("discovery.gems")} subtitle={t("discovery.gemsSub")} />
                <Shelf label={t("discovery.gems")}>
                  {d.gems.map((c) => (
                    <CommunityTile key={c.id} c={c} joined={joined.has(c.id)} />
                  ))}
                </Shelf>
              </Section>
            ) : null}

            {d.languages ? (
              <Section id="disc-languages">
                <SectionHeader id="disc-languages" icon={Globe2} title={t("discovery.aroundWorld")} subtitle={t("discovery.aroundWorldSub")} />
                <div className={cn("grid gap-4", d.languages.length > 1 && "lg:grid-cols-2")}>
                  {d.languages.map((l) => (
                    <div key={l.language} className="rounded-2xl bg-glitch-surface/60 p-3 ring-1 ring-glitch-border/60">
                      <div className="mb-1 flex items-center justify-between px-2">
                        <p className="font-display text-base font-semibold text-glitch-text">{langName(l.language)}</p>
                        <Link href={`/app/discover/communities?lang=${l.language}`} className="text-xs font-medium text-glitch-accent hover:underline">
                          {t("discovery.communitiesCount", { count: l.communities, n: l.communities })}
                        </Link>
                      </div>
                      <ul className={cn("grid gap-1 sm:grid-cols-2", (d.languages?.length ?? 0) === 1 && "lg:grid-cols-3")}>
                        {l.items.slice(0, 6).map((c) => (
                          <li key={c.id}>
                            <CommunityRow c={c} joined={joined.has(c.id)} />
                          </li>
                        ))}
                      </ul>
                    </div>
                  ))}
                </div>
              </Section>
            ) : null}

            {d.collections ? (
              <Section id="disc-collections" className="space-y-10">
                <SectionHeader id="disc-collections" icon={Layers} title={t("discovery.collections")} subtitle={t("discovery.collectionsSub")} />
                {d.collections.map((c) => (
                  <div key={c.key}>
                    <h3 className="mb-3 font-display text-base font-semibold text-glitch-text">{t(`discovery.collection.${c.key}`)}</h3>
                    <Shelf label={t(`discovery.collection.${c.key}`)}>
                      {c.items.map((x) => (
                        <CommunityTile key={x.id} c={x} joined={joined.has(x.id)} />
                      ))}
                    </Shelf>
                  </div>
                ))}
              </Section>
            ) : null}

            <Section id="disc-topics">
              <SectionHeader id="disc-topics" icon={Layers} title={t("discovery.topicWorlds")} subtitle={t("discovery.topicWorldsSub")} />
              <TopicWorlds pulse={d.pulse} />
            </Section>

            {d.newest ? (
              <Section id="disc-newest">
                <SectionHeader id="disc-newest" icon={Sprout} title={t("discovery.newest")} href="/app/discover/communities?sort=new" />
                <Shelf label={t("discovery.newest")}>
                  {d.newest.map((c) => (
                    <CommunityTile key={c.id} c={c} joined={joined.has(c.id)} />
                  ))}
                </Shelf>
              </Section>
            ) : null}
          </>
        ) : null}
      </div>
    </main>
  );
}
