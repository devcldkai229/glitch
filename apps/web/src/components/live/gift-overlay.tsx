"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { useQuery } from "@tanstack/react-query";
import { Eye, EyeOff, Gift as GiftIcon } from "lucide-react";

import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { isAnimationKey, isSvgaKey, SvgaMovie } from "@/components/cosmetics/svga-movie";
import type { WatchOverlay } from "@/components/live/live-watch";
import { useCosmeticPrefs } from "@/hooks/cosmetics/use-cosmetics";
import { useGiftEffects, useGifts } from "@/hooks/live/use-flares";
import { useLocale, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { useLiveSound } from "@/lib/live/sound";
import type { ProfileRef } from "@/lib/community/mappers";
import { pixelScale, placement } from "@/lib/cosmetics/sprite-math";
import type { Bilingual } from "@/lib/cosmetics/types";
import { isGiftFrame, refKey, TIER_HEIGHT, TIER_TARGET, type GiftEffect, type GiftFrame, type GiftTier } from "@/lib/live/flares";
import { cn } from "@/lib/utils";

// Viewer preference: hide gift effects (banners stay). Per device.
const HIDE_KEY = "glitch.live.hideGiftEffects";
const hideListeners = new Set<() => void>();
function readHidden(): boolean {
  try {
    return window.localStorage.getItem(HIDE_KEY) === "1";
  } catch {
    return false;
  }
}
function setHidden(v: boolean) {
  try {
    window.localStorage.setItem(HIDE_KEY, v ? "1" : "0");
  } catch {
    /* private mode: the toggle still works for this page view */
  }
  hidden = v;
  hideListeners.forEach((l) => l());
}
let hidden: boolean | null = null;
function useHiddenEffects(): boolean {
  return useSyncExternalStore(
    (cb) => {
      hideListeners.add(cb);
      return () => hideListeners.delete(cb);
    },
    () => (hidden ??= readHidden()),
    () => false,
  );
}

export function useBilingual() {
  const locale = useLocale();
  return (b: Bilingual | undefined) => (b ? (locale === "vi" ? b.vi : b.en) || b.en : "");
}

const BURST_MS = 4_000;

/** Disappears after `ms` (a timer callback, not a render-time effect). */
function useExpired(ms: number) {
  const [gone, setGone] = useState(false);
  useEffect(() => {
    const id = window.setTimeout(() => setGone(true), ms);
    return () => window.clearTimeout(id);
  }, [ms]);
  return gone;
}

/**
 * An SVGA gift (e.g. a full-height entry) where its designer placed it,
 * sized as a share of the player height for its tier, played once.
 */
export function SvgaGift({
  asset,
  tier,
  offset,
  box,
  sound = false,
  loop = false,
  replay = 0,
  onDone,
  onReady,
}: {
  asset: string;
  tier: GiftTier;
  offset?: [number, number];
  /** Designer-sized box [w, h] as fractions of the player (stretched); default: tier height, movie aspect. */
  box?: [number, number];
  sound?: boolean;
  loop?: boolean;
  replay?: number;
  onDone?: () => void;
  onReady?: (size: { width: number; height: number }) => void;
}) {
  const pos = placement(undefined, offset);
  const size = box ? { width: `${box[0] * 100}%`, height: `${box[1] * 100}%` } : { height: `${TIER_HEIGHT[tier] ?? 60}%` };
  return (
    <span
      className="pointer-events-none absolute flex -translate-x-1/2 -translate-y-1/2 justify-center"
      style={{ left: `${pos.left}%`, top: `${pos.top}%`, ...size }}
      data-testid="gift-effect"
      data-left={pos.left}
      data-top={pos.top}
      data-box={box ? box.join(",") : ""}
      data-format={isSvgaKey(asset) ? "svga" : "video"}
    >
      <SvgaMovie
        key={replay}
        asset={asset}
        mode={loop ? "loop" : "once"}
        sound={sound}
        stretch={Boolean(box)}
        className={box ? undefined : "h-full w-auto max-w-none"}
        onDone={onDone}
        onReady={onReady}
      />
    </span>
  );
}

/** One gift's effect where its designer placed it on the player (anchor + offset), played once. */
function GiftSprite({ frame, effect }: { frame: GiftFrame; effect?: GiftEffect }) {
  const [played, setPlayed] = useState(false);
  const sound = useLiveSound();
  const svga = isAnimationKey(effect?.render.asset);
  // A movie runs its own length (an SVGA entry may last several seconds); a safety net still clears it.
  const gone = useExpired(svga ? 20_000 : BURST_MS);
  const sheet = useSheet(svga ? undefined : effect?.render.asset);
  if (gone || played || !effect) return null;
  if (svga) {
    return (
      <SvgaGift
        asset={effect.render.asset}
        tier={frame.tier}
        offset={effect.render.offset}
        box={effect.render.box}
        sound={sound}
        onDone={() => setPlayed(true)}
      />
    );
  }
  if (!sheet) return null;
  const pos = placement(effect.render.anchor, effect.render.offset);
  return (
    <span
      className="absolute -translate-x-1/2 -translate-y-1/2"
      style={{ left: `${pos.left}%`, top: `${pos.top}%` }}
      data-testid="gift-effect"
      data-left={pos.left}
      data-top={pos.top}
    >
      <Sprite asset={effect.render.asset} mode="once" scale={pixelScale(sheet, TIER_TARGET[frame.tier] ?? 200)} onDone={() => setPlayed(true)} />
    </span>
  );
}

/** Who sent what; stays a few seconds even when effects are hidden. */
function GiftBanner({ frame, name, gift }: { frame: GiftFrame; name: string; gift: string }) {
  const t = useT();
  const gone = useExpired(BURST_MS);
  if (gone) return null;
  return (
    <p
      className={cn(
        "w-fit max-w-full truncate rounded-full bg-black/60 px-3 py-1 text-xs font-medium text-white ring-1 ring-white/15 backdrop-blur-sm",
        frame.tier === "EPIC" && "ring-amber-300/70",
      )}
      data-testid="gift-banner"
    >
      <GiftIcon className="mr-1 inline size-3.5 align-[-2px]" aria-hidden />
      {t("live.flares.sentBy", { name, qty: frame.quantity, gift })}
    </p>
  );
}

/**
 * Flares overlay (GL-ADR-042) above the player: each gift frame from the live
 * lane plays its pinned Cosmetics effect once and shows who sent it. Respects
 * reduced motion (Sprite shows a still frame), the cosmetics "play effects"
 * preference and a per-viewer hide toggle.
 */
export const GiftOverlay: WatchOverlay = ({ frames, giftsEnabled }) => {
  const t = useT();
  const pick = useBilingual();
  const prefs = useCosmeticPrefs();
  const hide = useHiddenEffects();
  const gifts = frames.filter(isGiftFrame).slice(-5);
  const catalog = useGifts(gifts.length > 0);
  const effects = useGiftEffects(gifts.map((g) => g.effect));
  const senders = [...new Set(gifts.map((g) => g.sender_id))].sort();
  const profiles = useQuery({
    queryKey: ["live", "profiles", senders.join(",")],
    enabled: senders.length > 0,
    queryFn: ({ signal }) => bffFetch<{ profiles: Record<string, ProfileRef> }>(`/api/bff/live/profiles?ids=${senders.join(",")}`, { signal }),
    staleTime: 5 * 60_000,
  });
  const names = Object.fromEntries((catalog.data?.items ?? []).map((g) => [g.sku, g.name]));
  if (!giftsEnabled && gifts.length === 0) return null;
  return (
    <div className="pointer-events-none absolute inset-0 overflow-hidden rounded-2xl" aria-live="polite">
      {!hide && prefs.playEffects
        ? gifts.map((g) => <GiftSprite key={g.gift_send_id} frame={g} effect={effects.data?.[refKey(g.effect)]} />)
        : null}
      <div className="absolute bottom-14 left-3 flex max-w-[70%] flex-col items-start gap-1.5">
        {gifts.map((g) => (
          <GiftBanner
            key={g.gift_send_id}
            frame={g}
            name={profiles.data?.profiles[g.sender_id]?.displayName ?? t("cosmetics.fx.someone")}
            gift={pick(names[g.sku]) || g.sku}
          />
        ))}
      </div>
      <button
        type="button"
        onClick={() => setHidden(!hide)}
        aria-pressed={hide}
        aria-label={hide ? t("live.flares.showEffects") : t("live.flares.hideEffects")}
        title={hide ? t("live.flares.showEffects") : t("live.flares.hideEffects")}
        className="pointer-events-auto absolute top-3 right-3 grid size-8 place-items-center rounded-full bg-black/50 text-white outline-none hover:bg-black/70 focus-visible:ring-2 focus-visible:ring-glitch-accent"
      >
        {hide ? <EyeOff className="size-4" aria-hidden /> : <Eye className="size-4" aria-hidden />}
      </button>
    </div>
  );
};
