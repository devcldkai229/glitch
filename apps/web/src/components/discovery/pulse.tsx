"use client";

import Link from "next/link";
import { useMemo, useState } from "react";

import { useFormat, useT } from "@/i18n/provider";
import type { TopicPulse } from "@/lib/discovery/types";
import { CATEGORIES, topicsByCategory } from "@/lib/discovery/visual";
import { cn } from "@/lib/utils";

/** Five sequential steps of one hue (the accent) mixed into the surface. */
const STEPS = [8, 22, 38, 56, 78];

function binOf(value: number, cuts: number[]): number {
  if (value <= 0) return -1;
  let b = 0;
  while (b < cuts.length && value > cuts[b]) b++;
  return Math.min(b, STEPS.length - 1);
}

/** Quantile cut points over the non-zero values (4 cuts → 5 bins). */
function quantileCuts(values: number[]): number[] {
  const v = values.filter((x) => x > 0).sort((a, b) => a - b);
  if (v.length === 0) return [];
  return [0.2, 0.4, 0.6, 0.8].map((q) => v[Math.min(v.length - 1, Math.floor(q * v.length))]);
}

function Spark({ values }: { values: number[] }) {
  const max = Math.max(1, ...values);
  const w = 120;
  const h = 28;
  const step = w / (values.length - 1 || 1);
  const pts = values.map((v, i) => `${(i * step).toFixed(1)},${(h - 2 - (v / max) * (h - 4)).toFixed(1)}`).join(" ");
  return (
    <svg width={w} height={h} viewBox={`0 0 ${w} ${h}`} aria-hidden className="overflow-visible">
      <line x1="0" x2={w} y1={h - 2} y2={h - 2} stroke="var(--glitch-border)" strokeWidth="1" />
      <polyline points={pts} fill="none" stroke="var(--glitch-accent)" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />
    </svg>
  );
}

/**
 * Community Pulse: the 49 topics grouped by category, each cell shaded by
 * its real 7-day activity (one hue, light → strong). Focus or hover shows the
 * last 24 hours and the most active communities; a table carries the same
 * numbers for screen readers.
 */
export function PulseViz({ topics }: { topics: TopicPulse[] }) {
  const t = useT();
  const fmt = useFormat();
  const byKey = useMemo(() => new Map(topics.map((p) => [p.topicKey, p])), [topics]);
  const cuts = useMemo(() => quantileCuts(topics.map((p) => p.activity7d)), [topics]);
  const groups = useMemo(() => topicsByCategory(), []);
  const [active, setActive] = useState<string | null>(null);
  const focus = active ? byKey.get(active) : null;

  return (
    <div className="space-y-4">
      <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_16rem]">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
          {CATEGORIES.map((cat) => (
            <div key={cat} className="rounded-2xl bg-glitch-surface p-3 ring-1 ring-glitch-border/60">
              <p className="mb-2 text-xs font-semibold tracking-wide text-glitch-muted uppercase">{t(`topics.categories.${cat}`)}</p>
              <ul className="flex flex-wrap gap-1.5">
                {(groups[cat] ?? []).filter((k) => k.includes(".")).map((k) => {
                  const p = byKey.get(k);
                  const bin = binOf(p?.activity7d ?? 0, cuts);
                  const pct = bin < 0 ? 0 : STEPS[bin];
                  return (
                    <li key={k}>
                      <Link
                        href={`/app/discover/topics/${k}`}
                        onMouseEnter={() => setActive(k)}
                        onFocus={() => setActive(k)}
                        aria-describedby="pulse-detail"
                        className={cn(
                          "block rounded-lg px-2 py-1 text-[12px] font-medium ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
                          active === k ? "ring-glitch-accent" : "ring-glitch-border/50",
                          pct >= 56 ? "text-glitch-bg" : "text-glitch-text",
                          !p || p.communities === 0 ? "opacity-50" : "",
                        )}
                        style={{ background: `color-mix(in oklab, var(--glitch-accent) ${pct}%, var(--glitch-surface-2))` }}
                      >
                        {t(`topics.labels.${k}`)}
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </div>
        <aside id="pulse-detail" aria-live="polite" className="rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border/60">
          {focus ? (
            <>
              <p className="font-display text-base font-semibold text-glitch-text">{t(`topics.labels.${focus.topicKey}`)}</p>
              <dl className="mt-3 grid grid-cols-2 gap-2 text-xs">
                <div>
                  <dt className="text-glitch-muted">{t("discovery.pulseCommunities")}</dt>
                  <dd className="font-display text-lg font-semibold text-glitch-text tabular-nums">{fmt.number(focus.communities)}</dd>
                </div>
                <div>
                  <dt className="text-glitch-muted">{t("discovery.pulseActive24h")}</dt>
                  <dd className="font-display text-lg font-semibold text-glitch-text tabular-nums">{fmt.number(focus.activeCommunities24h)}</dd>
                </div>
              </dl>
              <p className="mt-3 text-xs text-glitch-muted">{t("discovery.pulseLast24h", { n: fmt.number(focus.activity24h) })}</p>
              <div className="mt-1">
                <Spark values={focus.spark} />
              </div>
              {focus.top.length > 0 ? (
                <>
                  <p className="mt-3 text-xs text-glitch-muted">{t("discovery.pulseTop")}</p>
                  <ul className="mt-1 space-y-1 text-sm">
                    {focus.top.map((c) => (
                      <li key={c.id} className="truncate text-glitch-text">{c.name}</li>
                    ))}
                  </ul>
                </>
              ) : null}
            </>
          ) : (
            <p className="text-sm text-glitch-muted">{t("discovery.pulseHint")}</p>
          )}
        </aside>
      </div>
      <div className="flex items-center gap-2 text-[11px] text-glitch-muted" aria-hidden>
        <span>{t("discovery.pulseLess")}</span>
        {STEPS.map((s) => (
          <span key={s} className="h-2.5 w-6 rounded-sm" style={{ background: `color-mix(in oklab, var(--glitch-accent) ${s}%, var(--glitch-surface-2))` }} />
        ))}
        <span>{t("discovery.pulseMore")}</span>
      </div>
      <table className="sr-only">
        <caption>{t("discovery.pulseTitle")}</caption>
        <thead>
          <tr>
            <th scope="col">{t("discovery.pulseTopic")}</th>
            <th scope="col">{t("discovery.pulseCommunities")}</th>
            <th scope="col">{t("discovery.pulseActivity7d")}</th>
            <th scope="col">{t("discovery.pulseActive24h")}</th>
          </tr>
        </thead>
        <tbody>
          {topics.map((p) => (
            <tr key={p.topicKey}>
              <th scope="row">{t(`topics.labels.${p.topicKey}`)}</th>
              <td>{p.communities}</td>
              <td>{p.activity7d}</td>
              <td>{p.activeCommunities24h}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
