"use client";

import Image from "next/image";
import Link from "next/link";
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Compass, Plus, Search } from "lucide-react";

import { StatusBadge } from "@/components/community/status-badge";
import { buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Spotlight } from "@/components/ui/spotlight";
import type { CommunityWorld } from "@/data/community/types";
import type { TopicCategory } from "@/data/onboarding/topics";
import { ONBOARDING_TOPICS } from "@/data/onboarding/topics";
import { useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { getCommunityClient } from "@/lib/community/community-client";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { featuredCommunities, filterCommunities } from "@/lib/community/discover";
import { discoverItemToWorld } from "@/lib/community/discover-live";
import { joinCtaFor } from "@/lib/community/membership";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { communityAccentClass } from "@/lib/home/community-accent";
import { cn } from "@/lib/utils";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

const CATEGORIES: { id: TopicCategory | "all"; label: string }[] = [
  { id: "all", label: "All" },
  { id: "technology", label: "Technology" },
  { id: "gaming", label: "Gaming" },
  { id: "design", label: "Design" },
  { id: "learning", label: "Science" },
  { id: "entertainment", label: "Music" },
  { id: "building", label: "Creative" },
];

export function DiscoverView() {
  const live = isCommunityLive();
  const { accessToken, status: authStatus } = useCommunityAccessToken();
  const fixtureWorlds = useCommunityPreviewStore((s) => s.worlds);
  const membershipOf = useCommunityPreviewStore((s) => s.membershipOf);
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState<TopicCategory | "all">("all");
  const [topicKey, setTopicKey] = useState<string | null>(null);

  const discoverQ = useQuery({
    queryKey: communityQueryKeys.discover(),
    queryFn: async () =>
      getCommunityClient().discover(accessToken ?? "", { limit: 50 }),
    enabled: live && authStatus !== "loading",
    staleTime: 60_000,
  });

  const worlds: CommunityWorld[] = useMemo(() => {
    if (!live) return fixtureWorlds;
    return (discoverQ.data?.items ?? []).map(discoverItemToWorld);
  }, [live, fixtureWorlds, discoverQ.data?.items]);

  const filtered = useMemo(
    () =>
      live
        ? worlds.filter((c) => {
            const q = query.trim().toLowerCase();
            if (!q) return true;
            return (
              c.name.toLowerCase().includes(q) ||
              c.slug.toLowerCase().includes(q)
            );
          })
        : filterCommunities(worlds, { query, category, topicKey }),
    [live, worlds, query, category, topicKey],
  );
  const featured = useMemo(() => featuredCommunities(filtered), [filtered]);
  const hero = featured[0] ?? filtered[0];
  const rest = filtered.filter((c) => c.id !== hero?.id);

  const topicChips = useMemo(() => {
    if (category === "all") return ONBOARDING_TOPICS.slice(0, 8);
    return ONBOARDING_TOPICS.filter((t) => t.category === category).slice(0, 10);
  }, [category]);

  if (live && (discoverQ.isLoading || authStatus === "loading")) {
    return (
      <div className="flex min-h-[40vh] items-center justify-center text-sm text-glitch-muted">
        Loading discover…
      </div>
    );
  }

  if (live && discoverQ.isError) {
    return (
      <div className="mx-auto max-w-md px-4 py-16 text-center text-sm text-glitch-muted">
        {discoverQ.error instanceof Error
          ? discoverQ.error.message
          : "Discover failed."}
      </div>
    );
  }

  return (
    <div className="mx-auto w-full max-w-6xl px-4 py-8 sm:px-6 lg:px-8">
      <header className="mb-10 max-w-2xl">
        <p className="mb-2 flex items-center gap-2 text-sm text-glitch-muted">
          <Compass className="size-4 text-glitch-accent" aria-hidden />
          Discover{live ? " · live" : ""}
        </p>
        <h1 className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-4xl">
          Find your next corner of GLITCH.
        </h1>
        <p className="mt-3 text-base text-glitch-muted sm:text-lg">
          Explore spaces built around the things you love.
        </p>
        <div className="mt-6 flex flex-col gap-3 sm:flex-row sm:items-center">
          <div className="relative min-w-0 flex-1">
            <Search
              className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-glitch-muted"
              aria-hidden
            />
            <Input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search communities"
              className="h-10 border-glitch-border bg-glitch-surface/60 pl-9"
              aria-label="Search communities"
            />
          </div>
          <Link
            href="/app/discover/create"
            className={cn(
              buttonVariants(),
              "inline-flex h-10 items-center gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90",
            )}
          >
            <Plus className="size-4" aria-hidden />
            Create community
          </Link>
        </div>
      </header>

      {!live ? (
        <>
          <div className="mb-4 flex flex-wrap gap-2">
            {CATEGORIES.map((c) => (
              <button
                key={c.id}
                type="button"
                onClick={() => {
                  setCategory(c.id);
                  setTopicKey(null);
                }}
                className={cn(
                  "rounded-full px-3 py-1 text-xs font-medium transition-colors",
                  category === c.id
                    ? "bg-glitch-accent/20 text-glitch-accent ring-1 ring-glitch-accent/40"
                    : "bg-glitch-surface text-glitch-muted ring-1 ring-glitch-border hover:text-glitch-text",
                )}
              >
                {c.label}
              </button>
            ))}
          </div>

          <div className="mb-8 flex flex-wrap gap-2">
            {topicChips.map((t) => (
              <button
                key={t.key}
                type="button"
                onClick={() => setTopicKey(topicKey === t.key ? null : t.key)}
                className={cn(
                  "rounded-md px-2.5 py-1 text-[11px] transition-colors",
                  topicKey === t.key
                    ? "bg-glitch-surface text-glitch-text ring-1 ring-glitch-accent/50"
                    : "text-glitch-muted hover:bg-glitch-surface/80 hover:text-glitch-text",
                )}
              >
                {t.label}
              </button>
            ))}
          </div>
        </>
      ) : (
        <p className="mb-8 text-xs text-glitch-muted">
          Live discover lists public communities from Community #7 (topic filters
          are fixture-only).
        </p>
      )}

      {hero ? (
        <Link
          href={`/app/communities/${hero.slug}`}
          className="group relative mb-10 block overflow-hidden rounded-2xl ring-1 ring-glitch-border"
        >
          <div className="relative aspect-[21/9] min-h-[220px] w-full sm:aspect-[2.4/1]">
            <Image
              src={hero.coverImage}
              alt=""
              fill
              priority
              className="object-cover transition duration-500 group-hover:scale-[1.02]"
              sizes="(max-width: 1024px) 100vw, 1100px"
            />
            <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/55 to-transparent" />
            <Spotlight className="-top-40 left-0 md:-top-20 md:left-60" fill="white" />
            <div className="absolute inset-x-0 bottom-0 p-5 sm:p-8">
              <div className="mb-2 flex flex-wrap gap-2">
                <StatusBadge tone="accent">Featured</StatusBadge>
                <StatusBadge>{hero.visibility}</StatusBadge>
                <StatusBadge tone="neutral">{hero.joinPolicy.replaceAll("_", " ")}</StatusBadge>
                {membershipOf(hero.id) === "ACTIVE" ? (
                  <StatusBadge tone="ok">Joined</StatusBadge>
                ) : null}
              </div>
              <h2 className="font-display text-2xl font-semibold text-glitch-text sm:text-3xl">
                {hero.name}
              </h2>
              <p className="mt-2 max-w-xl text-sm text-glitch-muted sm:text-base">
                {hero.description}
              </p>
              <p className="mt-3 text-xs text-glitch-muted">
                {hero.memberCount.toLocaleString()} members · Open preview
              </p>
            </div>
          </div>
        </Link>
      ) : (
        <p className="mb-10 text-sm text-glitch-muted">No communities match this filter.</p>
      )}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {rest.map((c, i) => {
          const membership = membershipOf(c.id);
          const cta = joinCtaFor(c, membership);
          const tall = i % 5 === 0;
          return (
            <Link
              key={c.id}
              href={`/app/communities/${c.slug}`}
              className={cn(
                "group relative overflow-hidden rounded-xl ring-1 ring-glitch-border transition hover:ring-glitch-accent/40",
                tall ? "sm:row-span-2" : "",
              )}
            >
              <div className={cn("relative w-full", tall ? "aspect-[3/4] min-h-[280px]" : "aspect-[16/10]")}>
                <Image
                  src={c.coverImage}
                  alt=""
                  fill
                  className="object-cover transition duration-500 group-hover:scale-[1.03]"
                  sizes="(max-width: 640px) 100vw, 33vw"
                />
                <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/40 to-transparent" />
              </div>
              <div className="absolute inset-x-0 bottom-0 p-4">
                <div className="mb-2 flex items-center gap-2">
                  <span
                    className={cn(
                      "flex size-8 items-center justify-center rounded-lg font-display text-xs font-semibold",
                      communityAccentClass(c.accent),
                    )}
                  >
                    {c.lettermark}
                  </span>
                  <div className="min-w-0">
                    <p className="truncate font-display text-sm font-semibold text-glitch-text">
                      {c.name}
                    </p>
                    <p className="truncate text-[11px] text-glitch-muted">
                      {c.memberCount.toLocaleString()} · {cta.label}
                    </p>
                  </div>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  <StatusBadge>{c.visibility}</StatusBadge>
                  {membership === "ACTIVE" ? <StatusBadge tone="ok">Joined</StatusBadge> : null}
                  {membership === "PENDING" ? <StatusBadge tone="warn">Pending</StatusBadge> : null}
                </div>
              </div>
            </Link>
          );
        })}
      </div>
    </div>
  );
}
