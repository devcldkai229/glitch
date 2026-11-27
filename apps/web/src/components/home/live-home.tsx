"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowRight, AtSign, Compass, MessageSquareReply, Plus, Users } from "lucide-react";
import Link from "next/link";

import { CardsSkeleton, EmptyState, ErrorState } from "@/components/common/states";
import { buttonVariants } from "@/components/ui/button";
import { useShell } from "@/hooks/bff/use-shell";
import { useLiveNotifications } from "@/hooks/notification/use-live-notifications";
import { useFormat, useT } from "@/i18n/provider";
import type { DiscoverCommunityItemDto } from "@/lib/api/community-types";
import { bffFetch } from "@/lib/bff/client";
import { cn } from "@/lib/utils";

const ACCENTS = ["from-violet-500/30", "from-sky-500/30", "from-emerald-500/30", "from-amber-500/30", "from-rose-500/30", "from-fuchsia-500/30"];
function accentOf(id: string): string {
  let h = 0;
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return ACCENTS[h % ACCENTS.length];
}

function Lettermark({ name, id, size = "md" }: { name: string; id: string; size?: "md" | "lg" }) {
  return (
    <span
      className={cn(
        "flex shrink-0 items-center justify-center rounded-xl bg-gradient-to-br to-glitch-surface font-display font-semibold text-glitch-text ring-1 ring-glitch-border",
        accentOf(id),
        size === "lg" ? "size-12 text-base" : "size-10 text-sm",
      )}
      aria-hidden
    >
      {name.trim().slice(0, 2).toUpperCase()}
    </span>
  );
}

/**
 * Home on live data: your communities (with unread mentions), public
 * communities to explore and your latest mentions/replies — three parallel
 * requests, each with its own loading and error state.
 */
export function LiveHome() {
  const t = useT();
  const fmt = useFormat();
  const shell = useShell();
  const discover = useQuery({
    queryKey: ["community", "discover", "home"],
    queryFn: ({ signal }) =>
      bffFetch<{ items: DiscoverCommunityItemDto[] }>("/api/gw/community/v1/communities/discover?limit=8", { signal }),
    staleTime: 5 * 60_000,
  });
  const activity = useLiveNotifications("all", { limit: 6 });

  const me = shell.data?.me;
  const mine = shell.data?.communities ?? [];
  const mineIds = new Set(mine.map((c) => c.id));
  const explore = (discover.data?.items ?? []).filter((c) => !mineIds.has(c.id)).slice(0, 6);

  return (
    <main className="min-w-0 flex-1 overflow-y-auto px-4 py-6 sm:px-6 lg:px-8">
      <div className="mx-auto w-full max-w-5xl space-y-10">
        <header>
          <h2 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
            {me ? t("home.greeting", { name: me.displayName }) : t("common.loading")}
          </h2>
        </header>

        <section aria-labelledby="home-mine" className="space-y-4">
          <div className="flex items-center justify-between gap-3">
            <h3 id="home-mine" className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
              <Users className="size-4 text-glitch-accent" aria-hidden /> {t("nav.yourCommunities")}
            </h3>
            <Link href="/app/discover/create" className={buttonVariants({ size: "sm", variant: "outline" })}>
              <Plus aria-hidden /> {t("nav.createCommunity")}
            </Link>
          </div>
          {shell.isPending ? (
            <CardsSkeleton count={3} />
          ) : shell.isError ? (
            <ErrorState title={t("common.somethingWrong")} onRetry={() => void shell.refetch()} />
          ) : mine.length === 0 ? (
            <EmptyState icon={Users} title={t("home.continueEmpty")} />
          ) : (
            <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {mine.map((c) => (
                <li key={c.id}>
                  <Link
                    href={`/app/communities/${c.slug}/workspace`}
                    className="group flex items-center gap-3 rounded-2xl border border-glitch-border/70 bg-glitch-surface p-4 transition-colors outline-none hover:border-glitch-accent/50 focus-visible:ring-2 focus-visible:ring-glitch-accent"
                  >
                    <Lettermark name={c.name} id={c.id} />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-medium text-glitch-text">{c.name}</span>
                      <span className="block text-xs text-glitch-muted">{t("home.members", { count: c.memberCount })}</span>
                    </span>
                    {c.mentions > 0 ? (
                      <span className="rounded-full bg-glitch-accent px-2 py-0.5 text-xs font-semibold text-glitch-bg" aria-label={t("nav.unreadCount", { name: c.name, count: c.mentions })}>
                        {c.mentions > 99 ? "99+" : c.mentions}
                      </span>
                    ) : (
                      <ArrowRight className="size-4 text-glitch-muted opacity-0 transition-opacity group-hover:opacity-100" aria-hidden />
                    )}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>

        <div className="grid gap-10 lg:grid-cols-[minmax(0,1fr)_20rem]">
          <section aria-labelledby="home-discover" className="space-y-4">
            <div className="flex items-center justify-between gap-3">
              <h3 id="home-discover" className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
                <Compass className="size-4 text-glitch-accent" aria-hidden /> {t("home.discoverTitle")}
              </h3>
              <Link href="/app/discover/communities" className="text-sm text-glitch-accent hover:underline">
                {t("common.seeAll")}
              </Link>
            </div>
            {discover.isPending ? (
              <CardsSkeleton count={4} />
            ) : discover.isError ? (
              <ErrorState title={t("common.somethingWrong")} onRetry={() => void discover.refetch()} />
            ) : explore.length === 0 ? (
              <EmptyState icon={Compass} title={t("home.discoverEmpty")} />
            ) : (
              <ul className="grid gap-3 sm:grid-cols-2">
                {explore.map((c) => (
                  <li key={c.id}>
                    <Link
                      href={`/app/communities/${c.slug}`}
                      className="flex items-center gap-3 rounded-2xl border border-glitch-border/70 bg-glitch-surface/60 p-4 transition-colors outline-none hover:bg-glitch-surface focus-visible:ring-2 focus-visible:ring-glitch-accent"
                    >
                      <Lettermark name={c.name} id={c.id} size="lg" />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate font-medium text-glitch-text">{c.name}</span>
                        <span className="block text-xs text-glitch-muted">{t("home.members", { count: c.member_count })}</span>
                      </span>
                      <span className="text-xs font-medium text-glitch-accent">{t("home.join")}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </section>

          <section aria-labelledby="home-activity" className="space-y-4">
            <h3 id="home-activity" className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
              <AtSign className="size-4 text-glitch-accent" aria-hidden /> {t("home.activityTitle")}
            </h3>
            {activity.isPending ? (
              <CardsSkeleton count={2} />
            ) : activity.items.length === 0 ? (
              <EmptyState compact icon={MessageSquareReply} title={t("home.activityEmpty")} />
            ) : (
              <ul className="space-y-2">
                {activity.items.map((n) => (
                  <li key={n.id}>
                    <Link
                      href="/app/notifications"
                      className={cn(
                        "block rounded-xl border border-glitch-border/60 px-3 py-2.5 text-sm transition-colors hover:bg-glitch-surface/60",
                        !n.read && "border-glitch-accent/40 bg-glitch-accent/5",
                      )}
                    >
                      <span className="block truncate text-glitch-text">{n.headline}</span>
                      {n.preview ? <span className="mt-0.5 block truncate text-xs text-glitch-muted">{n.preview}</span> : null}
                      <span className="mt-1 block text-[11px] text-glitch-muted">{fmt.relative(n.createdAt)}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      </div>
    </main>
  );
}
