"use client";

import Link from "next/link";
import { Radio, Users } from "lucide-react";

import { Section, SectionHeader, SectionSkeleton, Shelf } from "@/components/discovery/primitives";
import { ErrorState } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { useLiveList } from "@/hooks/live/use-live";
import { useFormat, useT } from "@/i18n/provider";
import type { Broadcast, LiveRefs } from "@/lib/live/types";

export function LiveTile({ b, refs }: { b: Broadcast; refs: LiveRefs }) {
  const t = useT();
  const fmt = useFormat();
  const host = refs.profiles[b.host_user_id];
  const community = b.community_id ? refs.communities[b.community_id] : undefined;
  return (
    <Link
      href={`/app/live/${b.id}`}
      className="flex h-44 flex-col justify-between rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border/60 outline-none transition hover:ring-glitch-danger/60 focus-visible:ring-2 focus-visible:ring-glitch-accent"
    >
      <span className="inline-flex w-fit items-center gap-1 rounded-full bg-glitch-danger px-2 py-0.5 text-[11px] font-semibold text-white">
        <Radio className="size-3" aria-hidden /> {t("live.state.LIVE")}
      </span>
      <span className="line-clamp-2 font-medium text-glitch-text">{b.title}</span>
      <span className="flex items-center gap-2 text-xs text-glitch-muted">
        <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="sm" />
        <span className="min-w-0 flex-1 truncate">
          {host?.displayName ?? "…"}
          {community ? ` · ${community.name}` : ""}
        </span>
        <Users className="size-3" aria-hidden /> {fmt.number(b.viewers)}
      </span>
    </Link>
  );
}

/** "Live now" shelf (Home, Discover, a community). Hidden when nobody is live. */
export function LiveShelf({ id, scope = "broadcasts/live" }: { id: string; scope?: string }) {
  const t = useT();
  const q = useLiveList(scope, { limit: 12 });
  if (q.isPending) return <SectionSkeleton />;
  if (q.isError) {
    return (
      <Section id={id}>
        <SectionHeader id={id} icon={Radio} title={t("live.now")} />
        <ErrorState compact onRetry={() => void q.refetch()} />
      </Section>
    );
  }
  if (!q.data.items.length) return null;
  return (
    <Section id={id}>
      <SectionHeader id={id} icon={Radio} title={t("live.now")} subtitle={t("live.nowSub")} href="/app/live" />
      <Shelf label={t("live.now")} itemClass="w-[70vw] sm:w-64">
        {q.data.items.map((b) => (
          <LiveTile key={b.id} b={b} refs={q.data} />
        ))}
      </Shelf>
    </Section>
  );
}
