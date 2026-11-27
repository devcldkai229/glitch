"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Compass, Plus, Search } from "lucide-react";

import { CommunityIcon } from "@/components/common/user-avatar";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { InviteCodeForm } from "@/components/community/invite-code-form";
import { StatusBadge } from "@/components/community/status-badge";
import { buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useShell } from "@/hooks/bff/use-shell";
import { useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { useFormat, useT } from "@/i18n/provider";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { cn } from "@/lib/utils";

/** Public communities from Community #7 (guest-capable), searchable by name. */
export function DiscoverView() {
  const { accessToken, status: authStatus } = useCommunityAccessToken();
  const t = useT();
  const fmt = useFormat();
  const [query, setQuery] = useState("");
  const mine = useShell().data?.communities;
  const joined = useMemo(() => new Set((mine ?? []).map((c) => c.id)), [mine]);

  const discoverQ = useQuery({
    queryKey: communityQueryKeys.discover(),
    queryFn: () => getCommunityClient().discover(accessToken ?? "", { limit: 50 }),
    enabled: authStatus !== "loading",
    staleTime: 60_000,
  });

  const items = useMemo(() => {
    const q = query.trim().toLowerCase();
    const all = discoverQ.data?.items ?? [];
    if (!q) return all;
    return all.filter((c) => c.name.toLowerCase().includes(q) || c.slug.toLowerCase().includes(q));
  }, [discoverQ.data?.items, query]);

  return (
    <div className="mx-auto w-full max-w-6xl px-4 py-8 sm:px-6 lg:px-8">
      <header className="mb-10 max-w-2xl">
        <p className="mb-2 flex items-center gap-2 text-sm text-glitch-muted">
          <Compass className="size-4 text-glitch-accent" aria-hidden />
          {t("discover.eyebrow")}
        </p>
        <h1 className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-4xl">
          {t("discover.title")}
        </h1>
        <p className="mt-3 text-base text-glitch-muted sm:text-lg">{t("discover.subtitle")}</p>
        <div className="mt-6 flex flex-col gap-3 sm:flex-row sm:items-center">
          <div className="relative min-w-0 flex-1">
            <Search
              className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-glitch-muted"
              aria-hidden
            />
            <Input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t("discover.search")}
              className="h-10 border-glitch-border bg-glitch-surface/60 pl-9"
              aria-label={t("discover.search")}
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
            {t("discover.create")}
          </Link>
        </div>
        <InviteCodeForm />
      </header>

      {discoverQ.isLoading || authStatus === "loading" ? (
        <ListSkeleton rows={6} />
      ) : discoverQ.isError ? (
        <ErrorState
          title={t("discover.loadFailed")}
          description={t("states.errorBody")}
          onRetry={() => void discoverQ.refetch()}
        />
      ) : items.length === 0 ? (
        <EmptyState
          icon={Compass}
          title={query.trim() ? t("discover.empty") : t("discover.emptyAll")}
        />
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {items.map((c) => (
            <li key={c.id}>
              <Link
                href={`/app/communities/${encodeURIComponent(c.slug)}`}
                className="group flex h-full items-center gap-3 rounded-xl border border-glitch-border/80 bg-glitch-surface/30 p-4 transition hover:border-glitch-accent/40 hover:bg-glitch-surface/60 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
              >
                <CommunityIcon name={c.name} size="lg" />
                <div className="min-w-0 flex-1">
                  <p className="truncate font-display text-sm font-semibold text-glitch-text">{c.name}</p>
                  <p className="truncate text-xs text-glitch-muted">
                    {t("discover.members", { count: c.member_count, n: fmt.number(c.member_count) })}
                  </p>
                </div>
                {joined.has(c.id) ? <StatusBadge tone="ok">{t("discover.joined")}</StatusBadge> : null}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
