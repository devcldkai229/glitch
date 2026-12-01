"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useMemo, type CSSProperties } from "react";
import { ArrowLeft, Flame, Headphones, MessagesSquare, Rocket, Sprout } from "lucide-react";

import { DiscussionList, LiveRoomCard } from "@/components/discovery/activity";
import { useLanguageName } from "@/components/discovery/discover-hub";
import { CommunityRow, CommunityTile } from "@/components/discovery/community-cards";
import { DegradedNote, Section, SectionHeader, SectionSkeleton, Shelf } from "@/components/discovery/primitives";
import { EmptyState, ErrorState } from "@/components/common/states";
import { buttonVariants } from "@/components/ui/button";
import { useMotionBudget } from "@/hooks/use-motion-budget";
import { useFormat, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";
import type { TopicWorldPayload } from "@/lib/discovery/types";
import { artFor, catVar } from "@/lib/discovery/visual";
import { cn } from "@/lib/utils";

/** Topic World (GL-ADR-033): everything public and alive around one topic. */
export function TopicWorld({ topicKey }: { topicKey: string }) {
  const t = useT();
  const fmt = useFormat();
  const motion = useMotionBudget();
  const langName = useLanguageName();
  const q = useQuery({
    queryKey: bffKeys.topic(topicKey),
    queryFn: ({ signal }) => bffFetch<TopicWorldPayload>(`/api/bff/discover/topics/${encodeURIComponent(topicKey)}`, { signal }),
    staleTime: 60_000,
  });
  const d = q.data;
  const joined = useMemo(() => new Set(d?.joinedIds ?? []), [d?.joinedIds]);
  const art = artFor(topicKey);
  const p = d?.pulse;
  const empty = d && !d.trending && !d.newest && !d.rising && !d.discussions && !d.live;

  return (
    <main data-motion={motion} className="relative min-w-0 flex-1 overflow-y-auto">
      <header
        className="relative isolate overflow-hidden"
        style={{ "--cat": catVar(d?.category) } as CSSProperties}
      >
        {art ? (
          // eslint-disable-next-line @next/next/no-img-element -- static licensed topic art
          <img src={art} alt="" className="absolute inset-0 -z-10 size-full object-cover" />
        ) : null}
        <div className="absolute inset-0 -z-10 bg-linear-to-t from-glitch-bg via-glitch-bg/70 to-glitch-bg/20" aria-hidden />
        <div className="absolute inset-0 -z-10 mix-blend-color opacity-25" style={{ background: "var(--cat)" }} aria-hidden />
        <div className="mx-auto w-full max-w-[1600px] px-4 pt-6 pb-10 sm:px-6 lg:px-10 lg:pt-8 lg:pb-14">
          <Link href="/app/discover" className="inline-flex items-center gap-1.5 rounded-md text-sm text-glitch-text/80 hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none">
            <ArrowLeft className="size-4" aria-hidden /> {t("discovery.backToDiscover")}
          </Link>
          <p className="mt-10 text-sm font-medium text-glitch-text/80">{d ? t(`topics.groups.${d.category}`) : " "}</p>
          <h1 className="mt-1 font-display text-4xl font-bold tracking-tight text-glitch-text sm:text-6xl">{t(`topics.labels.${topicKey}`)}</h1>
          {p ? (
            <dl className="mt-6 flex flex-wrap gap-x-8 gap-y-3">
              <div>
                <dt className="text-xs text-glitch-text/70">{t("discovery.pulseCommunities")}</dt>
                <dd className="font-display text-2xl font-semibold text-glitch-text tabular-nums">{fmt.number(p.communities)}</dd>
              </div>
              {p.activeCommunities24h > 0 ? (
                <div>
                  <dt className="text-xs text-glitch-text/70">{t("discovery.pulseActive24h")}</dt>
                  <dd className="font-display text-2xl font-semibold text-glitch-text tabular-nums">{fmt.number(p.activeCommunities24h)}</dd>
                </div>
              ) : null}
              {d?.live ? (
                <div>
                  <dt className="text-xs text-glitch-text/70">{t("discovery.liveNow")}</dt>
                  <dd className="font-display text-2xl font-semibold text-glitch-text tabular-nums">{fmt.number(d.live.length)}</dd>
                </div>
              ) : null}
            </dl>
          ) : null}
          {d?.languages ? (
            <ul className="mt-5 flex flex-wrap gap-2" aria-label={t("discovery.languages")}>
              {d.languages.map((l) => (
                <li key={l.language}>
                  <Link
                    href={`/app/discover/communities?topic=${encodeURIComponent(topicKey)}&lang=${l.language}`}
                    className="rounded-full bg-glitch-bg/60 px-3 py-1 text-xs font-medium text-glitch-text ring-1 ring-glitch-border backdrop-blur hover:ring-glitch-accent/60"
                  >
                    {langName(l.language)} · {l.communities}
                  </Link>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      </header>

      <div className="mx-auto w-full max-w-[1600px] space-y-12 px-4 pb-10 sm:px-6 lg:px-10">
        {q.isPending ? (
          <SectionSkeleton tall />
        ) : q.isError ? (
          <ErrorState title={t("discovery.loadFailed")} description={t("states.errorBody")} onRetry={() => void q.refetch()} />
        ) : d ? (
          <>
            <DegradedNote sources={d.degraded} onRetry={() => void q.refetch()} />
            {empty ? (
              <EmptyState
                icon={Sprout}
                title={t("discovery.topicEmpty")}
                description={t("discovery.topicEmptyBody")}
                action={
                  <Link href="/app/discover/create" className={cn(buttonVariants(), "bg-glitch-accent text-glitch-bg")}>
                    {t("discover.create")}
                  </Link>
                }
              />
            ) : null}

            {d.live ? (
              <Section id="topic-live">
                <SectionHeader id="topic-live" icon={Headphones} title={t("discovery.liveNow")} />
                <Shelf label={t("discovery.liveNow")} itemClass="w-[80vw] sm:w-80">
                  {d.live.map((r) => (
                    <LiveRoomCard key={r.channelId} room={r} />
                  ))}
                </Shelf>
              </Section>
            ) : null}

            {d.trending ? (
              <Section id="topic-trending">
                <SectionHeader id="topic-trending" icon={Flame} title={t("discovery.trending")} href={`/app/discover/communities?topic=${encodeURIComponent(topicKey)}&sort=trending`} />
                <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                  {d.trending.map((c) => (
                    <li key={c.id}>
                      <CommunityTile c={c} joined={joined.has(c.id)} />
                    </li>
                  ))}
                </ul>
              </Section>
            ) : null}

            <div className="grid gap-12 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
              {d.discussions ? (
                <Section id="topic-discussions">
                  <SectionHeader id="topic-discussions" icon={MessagesSquare} title={t("discovery.trendingDiscussions")} subtitle={t("discovery.publicThreadsNote")} />
                  <DiscussionList items={d.discussions} />
                </Section>
              ) : null}
              <div className="space-y-12">
                {d.rising ? (
                  <Section id="topic-rising">
                    <SectionHeader id="topic-rising" icon={Rocket} title={t("discovery.rising")} />
                    <ul>
                      {d.rising.map((c) => (
                        <li key={c.id}>
                          <CommunityRow c={c} joined={joined.has(c.id)} />
                        </li>
                      ))}
                    </ul>
                  </Section>
                ) : null}
                {d.newest ? (
                  <Section id="topic-newest">
                    <SectionHeader id="topic-newest" icon={Sprout} title={t("discovery.newest")} />
                    <ul>
                      {d.newest.map((c) => (
                        <li key={c.id}>
                          <CommunityRow c={c} joined={joined.has(c.id)} />
                        </li>
                      ))}
                    </ul>
                  </Section>
                ) : null}
              </div>
            </div>

            {d.related.length > 0 ? (
              <Section id="topic-related">
                <SectionHeader id="topic-related" title={t("discovery.related")} />
                <ul className="flex flex-wrap gap-2">
                  {d.related.map((k) => (
                    <li key={k}>
                      <Link href={`/app/discover/topics/${k}`} className="rounded-full bg-glitch-surface px-3.5 py-1.5 text-sm text-glitch-text ring-1 ring-glitch-border hover:ring-glitch-accent/50">
                        {t(`topics.labels.${k}`)}
                      </Link>
                    </li>
                  ))}
                </ul>
              </Section>
            ) : null}
          </>
        ) : null}
      </div>
    </main>
  );
}
