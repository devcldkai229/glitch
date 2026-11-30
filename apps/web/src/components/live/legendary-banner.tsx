"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { useReducedMotion } from "motion/react";

import { SvgaMovie } from "@/components/cosmetics/svga-movie";
import type { LaneFrame } from "@/components/live/live-chat";
import { useLocale, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import type { ProfileRef } from "@/lib/community/mappers";
import { cn } from "@/lib/utils";

/** Banner artwork (600x200 SVGA, no sound). */
const ART = "/live/legendary-banner.svga";
/** How long one announcement stays (the text crosses the banner twice). */
const SHOW_MS = 9_000;
/** Announcements waiting beyond this are dropped (oldest first). */
const MAX_QUEUE = 5;

type Legendary = {
  type: "legendary";
  gift_send_id: string;
  broadcast_id: string;
  sender_id: string;
  recipient_id: string;
  quantity: number;
  gift: { en: string; vi: string };
};

function isLegendary(f: LaneFrame): f is LaneFrame & Legendary {
  return f.type === "legendary" && typeof f.gift_send_id === "string" && typeof f.broadcast_id === "string";
}

/**
 * Platform-wide LEGENDARY gift announcement at the top of a live: the
 * sender's name and the gift scroll across the banner; a click opens the live
 * that received it. Frames come from the live lane's global channel, so every
 * viewer of every broadcast sees each one once, in arrival order.
 */
export function LegendaryBanner({ frames, current, newTab = false }: { frames: LaneFrame[]; current: string; newTab?: boolean }) {
  const t = useT();
  const locale = useLocale();
  const router = useRouter();
  const reduced = useReducedMotion();
  // Announcements in arrival order, each once; the oldest MAX_QUEUE unshown are kept.
  const [done, setDone] = useState<ReadonlySet<string>>(() => new Set());
  const pending = useMemo(() => {
    const ids = new Set<string>();
    const out: Legendary[] = [];
    for (const f of frames) {
      if (isLegendary(f) && !ids.has(f.gift_send_id) && !done.has(f.gift_send_id)) {
        ids.add(f.gift_send_id);
        out.push(f);
      }
    }
    return out.slice(-MAX_QUEUE);
  }, [frames, done]);
  const shown = pending[0] ?? null;
  // The line enters from the right edge and leaves on the left, again and again.
  const line = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    const el = line.current;
    if (!shown || reduced || !el || typeof el.animate !== "function") return;
    const run = el.animate([{ transform: "translateX(0)" }, { transform: "translateX(-100%)" }], {
      duration: 4500,
      iterations: Infinity,
      easing: "linear",
    });
    return () => run.cancel();
  }, [shown, reduced]);
  // One at a time: the shown one is done after SHOW_MS, then the next appears.
  useEffect(() => {
    if (!shown) return;
    const id = window.setTimeout(() => setDone((d) => new Set(d).add(shown.gift_send_id)), SHOW_MS);
    return () => window.clearTimeout(id);
  }, [shown]);

  const sender = shown?.sender_id ?? "";
  const profiles = useQuery({
    queryKey: ["live", "profiles", sender],
    enabled: Boolean(sender),
    queryFn: ({ signal }) => bffFetch<{ profiles: Record<string, ProfileRef> }>(`/api/bff/live/profiles?ids=${sender}`, { signal }),
    staleTime: 5 * 60_000,
  });
  if (!shown) return null;
  const name = profiles.data?.profiles[sender]?.displayName ?? "…";
  const gift = (locale === "vi" ? shown.gift.vi : shown.gift.en) || shown.gift.en || shown.gift.vi;
  const qty = shown.quantity > 1 ? ` ×${shown.quantity}` : "";
  const open = () => {
    if (shown.broadcast_id === current) return;
    const href = `/app/live/${shown.broadcast_id}`;
    if (newTab) window.open(href, "_blank", "noopener");
    else router.push(href);
  };
  const words = (
    <>
      <b className="legendary-name">{name}</b> <span className="text-white/95">{t("live.legendary.sent")}</span>{" "}
      <b className="legendary-gift">
        {gift}
        {qty}
      </b>
    </>
  );

  return (
    <button
      key={shown.gift_send_id}
      type="button"
      onClick={open}
      aria-label={t("live.legendary.open", { name, gift })}
      className="pointer-events-auto absolute top-2 left-1/2 z-40 aspect-[3/1] w-[94%] max-w-[440px] -translate-x-1/2 cursor-pointer outline-none focus-visible:ring-2 focus-visible:ring-amber-300 motion-safe:animate-[legendary-in_420ms_ease-out]"
      data-testid="legendary-banner"
      data-broadcast={shown.broadcast_id}
    >
      <SvgaMovie asset={ART} mode="loop" stretch className="absolute inset-0" />
      {/* The running line sits in the banner's ribbon. */}
      <span className="absolute inset-x-[17%] top-[34%] bottom-[30%] flex items-center overflow-hidden" aria-hidden>
        <span
          className={cn(
            "block whitespace-nowrap font-display text-[clamp(13px,4.2cqw,19px)] leading-none font-extrabold tracking-tight text-white",
            reduced ? "mx-auto truncate" : "pl-[100%]",
          )}
          ref={line}
          style={{ textShadow: "0 1px 0 rgba(0,0,0,.55), 0 2px 6px rgba(120,0,60,.75)" }}
          data-testid="legendary-text"
        >
          {words}
        </span>
      </span>
    </button>
  );
}
