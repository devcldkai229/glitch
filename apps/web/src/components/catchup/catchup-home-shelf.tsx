"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { AtSign, Sparkles } from "lucide-react";
import { useMemo } from "react";

import { CommunityMark } from "@/components/discovery/artwork";
import { Section, SectionHeader } from "@/components/discovery/primitives";
import { useFormat, useT } from "@/i18n/provider";
import { catchupOverview } from "@/lib/catchup/api";
import type { YourCommunity } from "@/lib/discovery/types";

/**
 * Home: communities worth catching up on (AI-5). The overview is code only
 * (no model call); the section hides itself when nothing qualifies or
 * Catch-up is unavailable, so Home never waits on it.
 */
export function CatchupHomeShelf({ communities }: { communities: YourCommunity[] }) {
  const t = useT();
  const fmt = useFormat();
  const candidates = useMemo(
    () => communities.filter((c) => c.unread > 0).sort((a, b) => b.unread - a.unread).slice(0, 20),
    [communities],
  );
  const ids = candidates.map((c) => c.id);
  const q = useQuery({
    queryKey: ["catchup", "overview", ids.join(",")],
    queryFn: () => catchupOverview(ids),
    enabled: ids.length > 0,
    staleTime: 60_000,
    retry: false,
  });
  const byId = new Map(candidates.map((c) => [c.id, c]));
  const items = (q.data?.items ?? []).filter((i) => i.worth_catching_up && byId.has(i.community_id)).slice(0, 6);
  if (items.length === 0) return null;

  return (
    <Section id="home-catchup">
      <SectionHeader id="home-catchup" icon={Sparkles} title={t("catchup.homeTitle")} subtitle={t("catchup.homeSub")} href="/app/catchup/daily" />
      <ul className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {items.map((i) => {
          const c = byId.get(i.community_id)!;
          return (
            <li key={i.community_id}>
              <Link
                href={`/app/communities/${encodeURIComponent(c.slug)}/catchup`}
                className="flex items-center gap-3 rounded-2xl bg-glitch-surface p-3 ring-1 ring-glitch-border/60 transition hover:ring-glitch-accent/40 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
              >
                <CommunityMark community={c} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-semibold text-glitch-text">{c.name}</span>
                  <span className="flex flex-wrap items-center gap-x-2 text-xs text-glitch-muted">
                    <span>{t("catchup.unreadIn", { count: i.unread, n: fmt.number(i.unread), channels: i.channels_with_unread })}</span>
                    {i.mentions > 0 ? (
                      <span className="inline-flex items-center gap-0.5 text-glitch-accent">
                        <AtSign className="size-3" aria-hidden />
                        {t("catchup.mentions", { count: i.mentions, n: i.mentions })}
                      </span>
                    ) : null}
                  </span>
                </span>
                <span className="shrink-0 text-xs font-semibold text-glitch-accent">{t("catchup.cta")}</span>
              </Link>
            </li>
          );
        })}
      </ul>
    </Section>
  );
}
