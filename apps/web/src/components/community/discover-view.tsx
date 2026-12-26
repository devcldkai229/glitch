"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { ArrowLeft, Compass, Plus, Search, X } from "lucide-react";

import { CommunityTile } from "@/components/discovery/community-cards";
import { useLanguageName } from "@/components/discovery/discover-hub";
import { EmptyState, ErrorState } from "@/components/common/states";
import { InviteCodeForm } from "@/components/community/invite-code-form";
import { buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useShell } from "@/hooks/bff/use-shell";
import { useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { toCard, type CardWire } from "@/lib/discovery/shape";
import { CATEGORIES, topicsByCategory } from "@/lib/discovery/visual";
import { cn } from "@/lib/utils";

const PAGE = 24;
const SORTS = ["members", "trending", "rising", "gems", "new"] as const;

const selectClass =
  "h-10 rounded-lg border border-glitch-border bg-glitch-surface px-3 text-sm text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none";

/**
 * Community directory (GL-ADR-033): server-side search, topic, language and
 * sort over every public community, paged. Filters live in the URL so a
 * filtered view can be shared or reloaded.
 */
export function DiscoverView() {
  const t = useT();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const langName = useLanguageName();
  const sortParam = params.get("sort") ?? "";
  const sort = (SORTS as readonly string[]).includes(sortParam) ? sortParam : "members";
  const topic = params.get("topic") ?? "";
  const lang = params.get("lang") ?? "";
  const qParam = params.get("q") ?? "";
  const [query, setQuery] = useState(qParam);
  // Follow the URL when it changes elsewhere (back button, "clear").
  const [seenQ, setSeenQ] = useState(qParam);
  if (seenQ !== qParam) {
    setSeenQ(qParam);
    setQuery(qParam);
  }

  const mine = useShell().data?.communities;
  const joined = useMemo(() => new Set((mine ?? []).map((c) => c.id)), [mine]);
  const groups = useMemo(() => topicsByCategory(), []);

  const setParam = (k: string, v: string) => {
    const next = new URLSearchParams(params.toString());
    if (v) next.set(k, v);
    else next.delete(k);
    router.replace(`${pathname}${next.toString() ? `?${next}` : ""}`, { scroll: false });
  };

  // Debounced search into the URL (server-side ILIKE over public communities).
  useEffect(() => {
    const id = window.setTimeout(() => {
      if (query.trim() !== qParam) setParam("q", query.trim());
    }, 350);
    return () => window.clearTimeout(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- setParam reads the latest params
  }, [query]);

  const languages = useQuery({
    queryKey: ["discovery", "languages"],
    queryFn: ({ signal }) => bffFetch<{ items: { language: string; communities: number }[] }>("/api/gw/community/v1/discovery/languages", { signal }),
    staleTime: 5 * 60_000,
  });

  // Trending/rising/gems only list communities with enough recent activity;
  // "members" (default) lists every public community.
  const effectiveSort = sort;
  const list = useInfiniteQuery({
    queryKey: ["discovery", "directory", effectiveSort, topic, lang, qParam],
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => {
      const u = new URLSearchParams({ sort: effectiveSort, limit: String(PAGE), offset: String(pageParam) });
      if (topic) u.set("topic", topic);
      if (lang) u.set("lang", lang);
      if (qParam) u.set("q", qParam);
      return bffFetch<{ items: CardWire[] }>(`/api/gw/community/v1/discovery/communities?${u}`, { signal });
    },
    getNextPageParam: (last, all) => (last.items.length < PAGE || all.length * PAGE >= 1000 ? undefined : all.length * PAGE),
    staleTime: 60_000,
  });
  const items = useMemo(() => (list.data?.pages ?? []).flatMap((p) => p.items).map(toCard), [list.data]);
  const filtered = Boolean(qParam || topic || lang || sortParam);

  return (
    <div className="mx-auto w-full max-w-[1600px] px-4 py-6 sm:px-6 lg:px-10 lg:py-8">
      <Link href="/app/discover" className="inline-flex items-center gap-1.5 text-sm text-glitch-muted hover:text-glitch-text">
        <ArrowLeft className="size-4" aria-hidden /> {t("discovery.backToDiscover")}
      </Link>
      <header className="mt-4 mb-6 flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
        <div className="max-w-2xl">
          <h1 className="font-display text-3xl font-bold tracking-tight text-glitch-text sm:text-4xl">{t("discovery.directoryTitle")}</h1>
          <p className="mt-2 text-glitch-muted">{t("discovery.directorySub")}</p>
          <InviteCodeForm />
        </div>
        <Link href="/app/discover/create" className={cn(buttonVariants(), "h-10 gap-1.5 self-start bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90 lg:self-auto")}>
          <Plus className="size-4" aria-hidden /> {t("discover.create")}
        </Link>
      </header>

      <div className="sticky top-0 z-10 -mx-4 mb-6 flex flex-col gap-2 border-b border-glitch-border/50 bg-glitch-bg/90 px-4 py-3 backdrop-blur sm:-mx-6 sm:px-6 lg:-mx-10 lg:flex-row lg:items-center lg:px-10">
        <div className="relative min-w-0 flex-1">
          <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-glitch-muted" aria-hidden />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t("discover.search")}
            aria-label={t("discover.search")}
            className="h-10 border-glitch-border bg-glitch-surface pl-9"
          />
        </div>
        <div className="grid grid-cols-3 gap-2 lg:flex">
          <label className="sr-only" htmlFor="dir-topic">{t("discovery.filterTopic")}</label>
          <select id="dir-topic" className={cn(selectClass, "min-w-0 lg:w-52")} value={topic} onChange={(e) => setParam("topic", e.target.value)}>
            <option value="">{t("discovery.allTopics")}</option>
            {CATEGORIES.map((c) => (
              <optgroup key={c} label={t(`topics.groups.${c}`)}>
                {(groups[c] ?? []).map((k) => (
                  <option key={k} value={k}>
                    {t(`topics.labels.${k}`)}
                  </option>
                ))}
              </optgroup>
            ))}
          </select>
          <label className="sr-only" htmlFor="dir-lang">{t("discovery.filterLanguage")}</label>
          <select id="dir-lang" className={cn(selectClass, "min-w-0 lg:w-44")} value={lang} onChange={(e) => setParam("lang", e.target.value)}>
            <option value="">{t("discovery.allLanguages")}</option>
            {(languages.data?.items ?? []).map((l) => (
              <option key={l.language} value={l.language}>
                {langName(l.language)} ({l.communities})
              </option>
            ))}
          </select>
          <label className="sr-only" htmlFor="dir-sort">{t("discovery.sortBy")}</label>
          <select id="dir-sort" className={cn(selectClass, "min-w-0 lg:w-44")} value={sort} onChange={(e) => setParam("sort", e.target.value === "members" ? "" : e.target.value)}>
            {SORTS.map((s) => (
              <option key={s} value={s}>
                {t(`discovery.sort.${s}`)}
              </option>
            ))}
          </select>
        </div>
        {filtered ? (
          <button
            type="button"
            onClick={() => router.replace(pathname, { scroll: false })}
            className="inline-flex h-10 items-center justify-center gap-1 rounded-lg px-3 text-sm text-glitch-muted hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
          >
            <X className="size-4" aria-hidden /> {t("discovery.clearFilters")}
          </button>
        ) : null}
      </div>

      {list.isPending ? (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4" aria-hidden>
          {Array.from({ length: 8 }, (_, i) => (
            <li key={i} className="h-64 animate-pulse rounded-2xl bg-glitch-surface motion-reduce:animate-none" />
          ))}
        </ul>
      ) : list.isError ? (
        <ErrorState title={t("discover.loadFailed")} description={t("states.errorBody")} onRetry={() => void list.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={Compass} title={filtered ? t("discover.empty") : t("discover.emptyAll")} />
      ) : (
        <>
          <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
            {items.map((c) => (
              <li key={c.id}>
                <CommunityTile c={c} joined={joined.has(c.id)} />
              </li>
            ))}
          </ul>
          {list.hasNextPage ? (
            <div className="mt-8 flex justify-center">
              <button
                type="button"
                onClick={() => void list.fetchNextPage()}
                disabled={list.isFetchingNextPage}
                className={buttonVariants({ variant: "outline" })}
              >
                {list.isFetchingNextPage ? t("common.loading") : t("discovery.loadMore")}
              </button>
            </div>
          ) : null}
        </>
      )}
    </div>
  );
}
