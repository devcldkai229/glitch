"use client";

import { useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";

import { BannerArt, BannerLine, bannerOf, rectStyle } from "@/components/live/banner-layout";
import type { LaneFrame } from "@/components/live/live-chat";
import { useGiftEffects, useGifts } from "@/hooks/live/use-flares";
import { useLocale, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import type { ProfileRef } from "@/lib/community/mappers";
import { refKey, type GiftRef } from "@/lib/live/flares";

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
  sku?: string;
  /** The gift's pinned effect (its render carries the designed banner). */
  effect?: GiftRef;
  quantity: number;
  gift: { en: string; vi: string };
};

function isLegendary(f: LaneFrame): f is LaneFrame & Legendary {
  return f.type === "legendary" && typeof f.gift_send_id === "string" && typeof f.broadcast_id === "string";
}

/**
 * Platform-wide LEGENDARY gift announcement on a live: the sender's name and
 * the gift run across the gift's banner, laid out by its designer (where on
 * the player, where the line runs, how big); a click opens the live that
 * received it. Frames come from the live lane's global channel, so every
 * viewer of every broadcast sees each one once, in arrival order.
 */
export function LegendaryBanner({ frames, current, newTab = false }: { frames: LaneFrame[]; current: string; newTab?: boolean }) {
  const t = useT();
  const locale = useLocale();
  const router = useRouter();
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
  // One at a time: the shown one is done after SHOW_MS, then the next appears.
  useEffect(() => {
    if (!shown) return;
    const id = window.setTimeout(() => setDone((d) => new Set(d).add(shown.gift_send_id)), SHOW_MS);
    return () => window.clearTimeout(id);
  }, [shown]);

  // The gift's designed banner (default layout when it has none). The frame
  // carries the pinned effect; older frames fall back to the gift catalog.
  const pinned = shown?.effect && typeof shown.effect.item_id === "string" ? shown.effect : undefined;
  const gifts = useGifts(Boolean(shown) && !pinned);
  const ref = pinned ?? (shown?.sku ? gifts.data?.items.find((g) => g.sku === shown.sku)?.effect : undefined);
  const effects = useGiftEffects(ref ? [ref] : []);
  const spec = bannerOf(ref ? effects.data?.[refKey(ref)]?.render.banner : undefined);

  const sender = shown?.sender_id ?? "";
  const profiles = useQuery({
    queryKey: ["live", "profiles", sender],
    enabled: Boolean(sender),
    queryFn: ({ signal }) => bffFetch<{ profiles: Record<string, ProfileRef> }>(`/api/bff/live/profiles?ids=${sender}`, { signal }),
    staleTime: 5 * 60_000,
  });
  if (!shown) return null;
  const name = profiles.data?.profiles[sender]?.displayName ?? "…";
  const giftName = (locale === "vi" ? shown.gift.vi : shown.gift.en) || shown.gift.en || shown.gift.vi;
  const qty = shown.quantity > 1 ? ` ×${shown.quantity}` : "";
  const open = () => {
    if (shown.broadcast_id === current) return;
    const href = `/app/live/${shown.broadcast_id}`;
    if (newTab) window.open(href, "_blank", "noopener");
    else router.push(href);
  };

  return (
    <button
      key={shown.gift_send_id}
      type="button"
      onClick={open}
      aria-label={t("live.legendary.open", { name, gift: giftName })}
      style={rectStyle(spec.box)}
      className="pointer-events-auto absolute z-40 cursor-pointer outline-none focus-visible:ring-2 focus-visible:ring-amber-300 motion-safe:animate-[legendary-in_420ms_ease-out]"
      data-testid="legendary-banner"
      data-broadcast={shown.broadcast_id}
    >
      <BannerArt asset={spec.asset} />
      <BannerLine spec={spec} testId="legendary-text">
        <span className="legendary-name">{name}</span> <span className="text-white/90">{t("live.legendary.sent")}</span>{" "}
        <span className="legendary-gift">
          {giftName}
          {qty}
        </span>
      </BannerLine>
    </button>
  );
}
