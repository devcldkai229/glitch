"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { Compass, Flame, Headphones, Images, Megaphone, MessagesSquare, Radio, Sparkles, Users, UsersRound } from "lucide-react";

import { CatchupHomeShelf } from "@/components/catchup/catchup-home-shelf";
import { AnnouncementList, ContinueList, DiscussionList, LiveRoomCard, MediaGallery, PeopleStrip } from "@/components/discovery/activity";
import { CommunityMark } from "@/components/discovery/artwork";
import { CommunityTile, FeatureCard } from "@/components/discovery/community-cards";
import { DegradedNote, Section, SectionHeader, SectionSkeleton, Shelf } from "@/components/discovery/primitives";
import { ErrorState } from "@/components/common/states";
import { GlintShelf } from "@/components/glints/glint-shelf";
import { LiveShelf } from "@/components/live/live-now";
import { buttonVariants } from "@/components/ui/button";
import { useShell } from "@/hooks/bff/use-shell";
import { useMotionBudget } from "@/hooks/use-motion-budget";
import { useFormat, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";
import type { HomePayload, PersonItem, YourCommunity } from "@/lib/discovery/types";
import { cn } from "@/lib/utils";

function useHome() {
  return useQuery({
    queryKey: bffKeys.home,
    queryFn: ({ signal }) => bffFetch<HomePayload>("/api/bff/home", { signal }),
    staleTime: 30_000,
    refetchOnWindowFocus: true,
  });
}

function YourCommunities({ items }: { items: YourCommunity[] }) {
  const t = useT();
  return (
    <ul className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
      {items.map((c) => (
        <li key={c.id}>
          <Link
            href={`/app/communities/${encodeURIComponent(c.slug)}/workspace`}
            className="group flex items-center gap-3 rounded-2xl bg-glitch-surface p-3 ring-1 ring-glitch-border/60 transition hover:ring-glitch-accent/40 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
          >
            <CommunityMark community={c} />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm font-semibold text-glitch-text">{c.name}</span>
              <span className="flex items-center gap-2 text-xs text-glitch-muted">
                {c.liveRooms > 0 ? (
                  <span className="inline-flex items-center gap-1 text-glitch-danger">
                    <Radio className="size-3" aria-hidden /> {t("discovery.liveRooms", { count: c.liveRooms, n: c.liveRooms })}
                  </span>
                ) : (
                  <span>{t("discovery.members", { count: c.memberCount, n: c.memberCount })}</span>
                )}
              </span>
            </span>
            {c.unread > 0 ? (
              <span className="rounded-full bg-glitch-accent px-2 py-0.5 text-xs font-semibold text-glitch-bg tabular-nums" aria-label={t("discovery.unread", { count: c.unread, n: c.unread })}>
                {c.unread > 99 ? "99+" : c.unread}
              </span>
            ) : null}
          </Link>
        </li>
      ))}
    </ul>
  );
}

/**
 * Home (GL-ADR-033): a personal, living view of the spaces you belong to.
 * Only sections with real data render; a failed source hides its own
 * section and shows a small notice, never a blank page.
 */
export function HomeView() {
  const t = useT();
  const fmt = useFormat();
  const motion = useMotionBudget();
  const me = useShell().data?.me;
  const q = useHome();
  const d = q.data;
  const joined = useMemo(() => new Set((d?.communities ?? []).map((c) => c.id)), [d?.communities]);
  const people = useMemo(() => new Map<string, PersonItem>((d?.people ?? []).map((p) => [p.userId, p])), [d?.people]);
  const liveCount = d?.live?.length ?? 0;
  // Communities with something new: a count people can act on (a raw total
  // like "8,517 unread" across busy spaces says nothing).
  const unreadTotal = (d?.communities ?? []).filter((c) => c.unread > 0).length;
  const noCommunities = d && !d.communities && !d.degraded.includes("communities");

  return (
    <main data-motion={motion} className="relative min-w-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-[1600px] space-y-12 px-4 py-6 sm:px-6 lg:px-10 lg:py-8">
        <header className="flex flex-col gap-2">
          <p className="text-sm text-glitch-muted capitalize" suppressHydrationWarning>
            {fmt.date(new Date(), { weekday: "long", day: "numeric", month: "long" })}
          </p>
          <h1 className="font-display text-3xl font-bold tracking-tight text-glitch-text sm:text-4xl">
            {me ? t("home.greeting", { name: me.displayName }) : t("discovery.homeTitle")}
          </h1>
          {d && (liveCount > 0 || unreadTotal > 0) ? (
            <p className="text-sm text-glitch-muted sm:text-base">
              {liveCount > 0 ? t("discovery.homeLive", { count: liveCount, n: liveCount }) : null}
              {liveCount > 0 && unreadTotal > 0 ? " · " : null}
              {unreadTotal > 0 ? t("discovery.homeUnread", { count: unreadTotal, n: fmt.number(unreadTotal) }) : null}
            </p>
          ) : null}
        </header>

        {q.isPending ? (
          <div className="space-y-12">
            <div className="h-80 animate-pulse rounded-3xl bg-glitch-surface motion-reduce:animate-none" />
            <SectionSkeleton />
            <SectionSkeleton />
          </div>
        ) : q.isError ? (
          <ErrorState title={t("discovery.loadFailed")} description={t("states.errorBody")} onRetry={() => void q.refetch()} />
        ) : d ? (
          <>
            <DegradedNote sources={d.degraded} onRetry={() => void q.refetch()} />

            {noCommunities ? (
              <section className="relative overflow-hidden rounded-3xl bg-glitch-surface p-6 ring-1 ring-glitch-border/60 sm:p-10">
                <div className="absolute inset-0 bg-[radial-gradient(80%_120%_at_100%_0%,color-mix(in_oklab,var(--glitch-accent)_22%,transparent),transparent_60%)]" aria-hidden />
                <div className="relative max-w-xl">
                  <Compass className="size-8 text-glitch-accent" aria-hidden />
                  <h2 className="mt-4 font-display text-2xl font-bold text-glitch-text sm:text-3xl">{t("discovery.emptyHomeTitle")}</h2>
                  <p className="mt-2 text-glitch-muted">{t("discovery.emptyHomeBody")}</p>
                  <div className="mt-6 flex flex-wrap gap-3">
                    <Link href="/app/discover" className={cn(buttonVariants(), "bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}>
                      {t("discovery.exploreCta")}
                    </Link>
                    <Link href="/app/profile/interests" className={buttonVariants({ variant: "outline" })}>
                      {t("discovery.pickInterests")}
                    </Link>
                  </div>
                </div>
              </section>
            ) : null}

            {d.communities ? <CatchupHomeShelf communities={d.communities} /> : null}

            {d.spotlight ? (
              <Section id="home-spotlight">
                <SectionHeader id="home-spotlight" icon={Sparkles} title={t("discovery.spotlight")} subtitle={t("discovery.spotlightSub")} href="/app/discover" />
                <div className="grid gap-3 lg:grid-cols-3 lg:grid-rows-2">
                  <FeatureCard c={d.spotlight[0]} joined={false} priority className="lg:col-span-2 lg:row-span-2 lg:min-h-[26rem]" />
                  {d.spotlight.slice(1, 3).map((c) => (
                    <FeatureCard key={c.id} c={c} joined={false} className="min-h-52 lg:min-h-0" />
                  ))}
                </div>
              </Section>
            ) : null}

            {d.live ? (
              <Section id="home-live">
                <SectionHeader id="home-live" icon={Headphones} title={t("discovery.happeningNow")} subtitle={t("discovery.happeningNowSub")} />
                <Shelf label={t("discovery.happeningNow")} itemClass="w-[80vw] sm:w-80">
                  {d.live.map((r) => (
                    <LiveRoomCard key={r.channelId} room={r} people={people} />
                  ))}
                </Shelf>
              </Section>
            ) : null}

            <LiveShelf id="home-live-now" />
            <GlintShelf id="home-glints" />

            {d.continue || d.people ? (
              <div className="grid gap-12 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
                {d.continue ? (
                  <Section id="home-continue">
                    <SectionHeader id="home-continue" icon={MessagesSquare} title={t("home.continueTitle")} />
                    <ContinueList items={d.continue} />
                  </Section>
                ) : null}
                {d.people ? (
                  <Section id="home-people">
                    <SectionHeader id="home-people" icon={UsersRound} title={t("discovery.yourPeople")} href="/app/messages/friends" />
                    <PeopleStrip people={d.people} />
                  </Section>
                ) : null}
              </div>
            ) : null}

            {d.highlights ? (
              <Section id="home-highlights">
                <MediaGallery
                  items={d.highlights}
                  profiles={d.profiles}
                  header={<SectionHeader id="home-highlights" icon={Images} title={t("discovery.highlights")} subtitle={t("discovery.highlightsSub")} />}
                />
              </Section>
            ) : null}

            {d.announcements || d.discussions ? (
              <div className="grid gap-12 xl:grid-cols-2">
                {d.announcements ? (
                  <Section id="home-announcements">
                    <SectionHeader id="home-announcements" icon={Megaphone} title={t("discovery.announcements")} />
                    <AnnouncementList items={d.announcements} profiles={d.profiles} />
                  </Section>
                ) : null}
                {d.discussions ? (
                  <Section id="home-discussions">
                    <SectionHeader id="home-discussions" icon={MessagesSquare} title={t("discovery.yourDiscussions")} />
                    <DiscussionList items={d.discussions} />
                  </Section>
                ) : null}
              </div>
            ) : null}

            {d.communities ? (
              <Section id="home-communities">
                <SectionHeader
                  id="home-communities"
                  icon={Users}
                  title={t("nav.yourCommunities")}
                  action={
                    <Link href="/app/discover/create" className={buttonVariants({ size: "sm", variant: "outline" })}>
                      {t("nav.createCommunity")}
                    </Link>
                  }
                />
                <YourCommunities items={d.communities} />
              </Section>
            ) : null}

            {d.trending ? (
              <Section id="home-trending">
                <SectionHeader id="home-trending" icon={Flame} title={t("discovery.trendingDiscussions")} subtitle={t("discovery.trendingDiscussionsSub")} href="/app/discover" />
                <DiscussionList items={d.trending} />
              </Section>
            ) : null}

            {d.recommended ? (
              <Section id="home-recommended">
                <SectionHeader
                  id="home-recommended"
                  icon={Compass}
                  title={t("discovery.recommended")}
                  subtitle={d.interests.length ? t("discovery.recommendedSub") : t("discovery.recommendedNoInterests")}
                  href="/app/discover/communities"
                />
                <Shelf label={t("discovery.recommended")}>
                  {d.recommended.map((c) => (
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
