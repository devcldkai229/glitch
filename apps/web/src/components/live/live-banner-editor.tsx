"use client";

import { useMemo, useRef, useState } from "react";
import { ChevronDown, ChevronUp, Loader2, Pause, Play, RotateCcw, Save, X } from "lucide-react";
import { toast } from "sonner";

import { useMe } from "@/components/cosmetics/shop-view";
import { RectHandles } from "@/components/designer/banner-designer";
import { errorMessage } from "@/components/designer/effects-tab";
import { BannerArt, BannerLine, DEFAULT_BANNER } from "@/components/live/banner-layout";
import { useBilingual } from "@/components/live/gift-overlay";
import { useAnimations, useDesignerGiftEffects, useSaveGiftEffect, type DesignerGiftEffect } from "@/hooks/cosmetics/use-designer";
import { useT } from "@/i18n/provider";
import type { GiftBanner } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

const FIELD = "h-8 w-full rounded-lg border border-white/15 bg-black/40 px-2 text-xs text-white outline-none focus-visible:ring-2 focus-visible:ring-amber-300";

/**
 * Designer tool on a real live: lay out a LEGENDARY gift's banner on the
 * player itself (this live's size and orientation). Drag the banner to
 * place it and its four corners to stretch it; the blue box inside is where
 * the sender and gift run, moved and stretched the same way. A sample line
 * runs so the designer sees the result; Save stores it on the gift effect
 * (Cosmetics; a published gift gets a new revision that new sends pin).
 * Nothing is shown to viewers until saved.
 */
export function LiveBannerEditor({ onClose }: { onClose: () => void }) {
  const t = useT();
  const me = useMe();
  const pick = useBilingual();
  const fx = useDesignerGiftEffects();
  const animations = useAnimations();
  const save = useSaveGiftEffect();
  const legendary = useMemo(
    () => (fx.data?.items ?? []).filter((g) => g.rarity === "LEGENDARY" && g.status !== "REVOKED" && g.status !== "RETIRED"),
    [fx.data],
  );
  const [slug, setSlug] = useState<string>("");
  const [drafts, setDrafts] = useState<Record<string, GiftBanner>>({});
  const [running, setRunning] = useState(true);
  // Folded, the panel is one row so the whole player is free to lay out on.
  const [folded, setFolded] = useState(false);
  const stage = useRef<HTMLDivElement | null>(null);
  const bannerRef = useRef<HTMLDivElement | null>(null);

  const gift: DesignerGiftEffect | undefined = legendary.find((g) => g.slug === slug) ?? legendary[0];
  const spec: GiftBanner = (gift && drafts[gift.slug]) ?? gift?.render.banner ?? DEFAULT_BANNER;
  const dirty = Boolean(gift && drafts[gift.slug]);
  const set = (patch: Partial<GiftBanner>) => gift && setDrafts((d) => ({ ...d, [gift.slug]: { ...spec, ...patch } }));

  const doSave = () => {
    if (!gift) return;
    save.mutate(
      { slug: gift.slug, rarity: gift.rarity, name: gift.name, render: { ...gift.render, banner: spec }, price: gift.price, tier: gift.tier, expected_version: gift.version },
      {
        onSuccess: () => {
          setDrafts((d) => {
            const next = { ...d };
            delete next[gift.slug];
            return next;
          });
          toast.success(t("live.bannerEdit.saved", { gift: pick(gift.name) }));
        },
        onError: (e) => toast.error(errorMessage(t, e)),
      },
    );
  };

  return (
    <div className="absolute inset-0 z-40 select-none" data-testid="live-banner-editor">
      {/* The player itself is the stage: fractions are of this frame. */}
      <div ref={stage} className="absolute inset-0 bg-black/25">
        {gift ? (
          <RectHandles host={stage} rect={spec.box} onRect={(box) => set({ box })} label={t("designer.banner.box")} tone="amber" testId="live-banner-box">
            <div ref={bannerRef} className="pointer-events-none absolute inset-0">
              <BannerArt asset={spec.asset} />
              <BannerLine spec={spec} running={running} testId="live-banner-sample">
                <span className="legendary-name">{me.name}</span> <span className="text-white/90">{t("live.legendary.sent")}</span>{" "}
                <span className="legendary-gift">{pick(gift.name)}</span>
              </BannerLine>
            </div>
            <div className="absolute inset-0">
              <RectHandles host={bannerRef} rect={spec.text} onRect={(text) => set({ text })} label={t("designer.banner.text")} tone="sky" testId="live-banner-text" />
            </div>
          </RectHandles>
        ) : null}
      </div>

      {/* Controls: a compact panel at the bottom of the player. */}
      <div className={cn("absolute inset-x-2 bottom-2 z-50 space-y-2 rounded-2xl bg-[#15161d]/95 text-white shadow-2xl backdrop-blur-md", folded ? "p-2" : "p-3")}>
        <div className="flex items-center gap-2">
          <h2 className="text-sm font-semibold">{t("live.bannerEdit.title")}</h2>
          {dirty ? <span className="rounded-full bg-amber-400/15 px-2 py-0.5 text-[10px] text-amber-200">{t("live.bannerEdit.unsaved")}</span> : null}
          {folded && gift ? (
            <button
              type="button"
              disabled={!dirty || save.isPending}
              onClick={doSave}
              className="ml-auto inline-flex h-7 items-center gap-1 rounded-full bg-amber-400 px-3 text-xs font-semibold text-black outline-none focus-visible:ring-2 focus-visible:ring-amber-200 disabled:opacity-50"
            >
              <Save className="size-3.5" aria-hidden /> {t("live.bannerEdit.save")}
            </button>
          ) : null}
          <button
            type="button"
            onClick={() => setFolded((f) => !f)}
            aria-expanded={!folded}
            aria-label={folded ? t("live.bannerEdit.unfold") : t("live.bannerEdit.fold")}
            title={folded ? t("live.bannerEdit.unfold") : t("live.bannerEdit.fold")}
            className={cn(
              "grid size-7 place-items-center rounded-full text-white/70 outline-none hover:bg-white/10 hover:text-white focus-visible:ring-2 focus-visible:ring-amber-300",
              !folded && "ml-auto",
            )}
            data-testid="live-banner-fold"
          >
            {folded ? <ChevronUp className="size-4" aria-hidden /> : <ChevronDown className="size-4" aria-hidden />}
          </button>
          <button
            type="button"
            onClick={onClose}
            aria-label={t("live.bannerEdit.close")}
            className="grid size-7 place-items-center rounded-full text-white/70 outline-none hover:bg-white/10 hover:text-white focus-visible:ring-2 focus-visible:ring-amber-300"
            data-testid="live-banner-close"
          >
            <X className="size-4" aria-hidden />
          </button>
        </div>
        {folded ? null : fx.isPending ? (
          <p className="text-xs text-white/60">
            <Loader2 className="mr-1 inline size-3.5 motion-safe:animate-spin" aria-hidden />
            {t("live.bannerEdit.loading")}
          </p>
        ) : legendary.length === 0 ? (
          <p className="text-xs text-white/70">{t("live.bannerEdit.none")}</p>
        ) : (
          <>
            <div className="grid grid-cols-2 gap-2">
              <label className="space-y-1 text-[11px] text-white/60">
                {t("live.bannerEdit.gift")}
                <select className={FIELD} value={gift?.slug ?? ""} onChange={(e) => setSlug(e.target.value)} data-testid="live-banner-gift">
                  {legendary.map((g) => (
                    <option key={g.slug} value={g.slug}>
                      {pick(g.name)}
                      {drafts[g.slug] ? " •" : ""}
                    </option>
                  ))}
                </select>
              </label>
              <label className="space-y-1 text-[11px] text-white/60">
                {t("designer.banner.art")}
                <select className={FIELD} value={spec.asset ?? ""} onChange={(e) => set({ asset: e.target.value || undefined })} data-testid="live-banner-art">
                  <option value="">{t("designer.banner.defaultArt")}</option>
                  {(animations.data?.items ?? []).map((a) => (
                    <option key={a.id} value={a.key}>
                      {a.name}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <label className="grid grid-cols-[auto_1fr_auto] items-center gap-2 text-[11px] text-white/60">
              {t("designer.banner.font")}
              <input
                type="range"
                min={50}
                max={200}
                step={5}
                value={Math.round((spec.font || 1) * 100)}
                onChange={(e) => set({ font: Number(e.target.value) / 100 })}
                className="accent-amber-400"
                data-testid="live-banner-font"
              />
              <span className="w-9 text-right tabular-nums">{Math.round((spec.font || 1) * 100)}%</span>
            </label>
            <p className="text-[11px] leading-snug text-white/55">{t("live.bannerEdit.hint")}</p>
            <div className="flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                onClick={() => setRunning((r) => !r)}
                className="inline-flex h-8 items-center gap-1 rounded-full px-3 text-xs ring-1 ring-white/20 outline-none hover:bg-white/10 focus-visible:ring-2 focus-visible:ring-amber-300"
                data-testid="live-banner-play"
              >
                {running ? <Pause className="size-3.5" aria-hidden /> : <Play className="size-3.5" aria-hidden />}
                {running ? t("designer.banner.stop") : t("designer.banner.play")}
              </button>
              <button
                type="button"
                onClick={() => set({ ...DEFAULT_BANNER, asset: spec.asset })}
                className="inline-flex h-8 items-center gap-1 rounded-full px-3 text-xs text-white/75 outline-none hover:bg-white/10 focus-visible:ring-2 focus-visible:ring-amber-300"
              >
                <RotateCcw className="size-3.5" aria-hidden /> {t("designer.banner.reset")}
              </button>
              <button
                type="button"
                disabled={!dirty || save.isPending}
                onClick={doSave}
                className={cn(
                  "ml-auto inline-flex h-8 items-center gap-1 rounded-full bg-amber-400 px-4 text-xs font-semibold text-black outline-none focus-visible:ring-2 focus-visible:ring-amber-200",
                  "disabled:opacity-50",
                )}
                data-testid="live-banner-save"
              >
                {save.isPending ? <Loader2 className="size-3.5 motion-safe:animate-spin" aria-hidden /> : <Save className="size-3.5" aria-hidden />}
                {t("live.bannerEdit.save")}
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
