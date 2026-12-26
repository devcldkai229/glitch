"use client";

import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";

import { LiveRoomCard } from "@/components/discovery/activity";
import { CommunityRow } from "@/components/discovery/community-cards";
import { useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { DROP_IN_INTENTS, matchesIntent, RADAR_INTENTS, toCard, type CardWire } from "@/lib/discovery/shape";
import type { LiveRoom } from "@/lib/discovery/types";
import { cn } from "@/lib/utils";

function Chips<T extends string>({ label, options, value, onChange }: { label: string; options: readonly T[]; value: T; onChange: (v: T) => void }) {
  const t = useT();
  return (
    <div role="radiogroup" aria-label={label} className="flex flex-wrap gap-2">
      {options.map((o) => (
        <button
          key={o}
          type="button"
          role="radio"
          aria-checked={value === o}
          onClick={() => onChange(o)}
          className={cn(
            "rounded-full px-3.5 py-1.5 text-sm font-medium ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
            value === o ? "bg-glitch-accent text-glitch-bg ring-glitch-accent" : "bg-glitch-surface text-glitch-text ring-glitch-border hover:ring-glitch-accent/50",
          )}
        >
          {t(`discovery.intent.${o}`)}
        </button>
      ))}
    </div>
  );
}

/**
 * Community Radar: "what are you looking for?" mapped to topic groups (said
 * plainly under the chips), ranked by the real trending score.
 */
export function RadarPanel({ joined }: { joined: ReadonlySet<string> }) {
  const t = useT();
  const [intent, setIntent] = useState<(typeof RADAR_INTENTS)[number]>("inspiration");
  const q = useQuery({
    queryKey: ["discovery", "radar", intent],
    queryFn: ({ signal }) =>
      bffFetch<{ items: CardWire[] }>(`/api/gw/community/v1/discovery/communities?intent=${intent}&sort=trending&limit=6`, { signal }),
    staleTime: 60_000,
  });
  const items = (q.data?.items ?? []).map(toCard);
  return (
    <div className="rounded-3xl bg-glitch-surface/60 p-4 ring-1 ring-glitch-border/60 sm:p-5">
      <Chips label={t("discovery.radarTitle")} options={RADAR_INTENTS} value={intent} onChange={setIntent} />
      <p className="mt-2 text-xs text-glitch-muted">{t(`discovery.intentHint.${intent}`)}</p>
      <div className="mt-3 min-h-24">
        {q.isPending ? (
          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3" aria-hidden>
            {Array.from({ length: 3 }, (_, i) => (
              <div key={i} className="h-14 animate-pulse rounded-xl bg-glitch-surface-2 motion-reduce:animate-none" />
            ))}
          </div>
        ) : q.isError ? (
          <p className="text-sm text-glitch-muted">
            {t("discovery.sectionFailed")}{" "}
            <button type="button" className="text-glitch-accent hover:underline" onClick={() => void q.refetch()}>
              {t("common.retry")}
            </button>
          </p>
        ) : items.length === 0 ? (
          <p className="text-sm text-glitch-muted">{t("discovery.radarEmpty")}</p>
        ) : (
          <ul className="grid gap-1 sm:grid-cols-2 lg:grid-cols-3">
            {items.map((c) => (
              <li key={c.id}>
                <CommunityRow c={c} joined={joined.has(c.id)} />
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

/** Drop In: live rooms filtered by mood (topic groups); moods with no room are hidden. */
export function DropInPanel({ rooms }: { rooms: LiveRoom[] }) {
  const t = useT();
  const available = useMemo(
    () => DROP_IN_INTENTS.filter((i) => rooms.some((r) => matchesIntent(i, r.community.topicKeys, r.community.language))),
    [rooms],
  );
  const options = useMemo(() => ["all", ...available] as const, [available]);
  const [intent, setIntent] = useState<string>("all");
  const shown = intent === "all" ? rooms : rooms.filter((r) => matchesIntent(intent, r.community.topicKeys, r.community.language));
  return (
    <div className="space-y-3">
      {available.length > 0 ? <Chips label={t("discovery.dropInTitle")} options={options} value={intent} onChange={setIntent} /> : null}
      {intent !== "all" ? <p className="text-xs text-glitch-muted">{t(`discovery.intentHint.${intent}`)}</p> : null}
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {shown.slice(0, 9).map((r) => (
          <li key={r.channelId}>
            <LiveRoomCard room={r} />
          </li>
        ))}
      </ul>
    </div>
  );
}
