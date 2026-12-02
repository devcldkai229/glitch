"use client";

import { useState } from "react";
import { Check, Gift, Loader2, RotateCcw, Sparkles } from "lucide-react";

import { UserAvatar } from "@/components/common/user-avatar";
import { BuyPackButton, CoinPrice } from "@/components/cosmetics/buy-pack";
import { DecoratedAvatar, Nameplate, ProfileDecor } from "@/components/cosmetics/decorations";
import { ItemPreview, type Me } from "@/components/cosmetics/item-preview";
import { buttonVariants } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { useFormat, useT } from "@/i18n/provider";
import { previewTrigger } from "@/lib/cosmetics/triggers";
import type { Bilingual, CatalogCollection, CatalogItem, CatalogSet, Loadout, SlotKey } from "@/lib/cosmetics/types";
import { SLOT_ORDER } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

export type Pack = { set: CatalogSet; col?: CatalogCollection; items: CatalogItem[] };

/** The pack's items in slot order. */
export function packItems(set: CatalogSet, items: CatalogItem[]): CatalogItem[] {
  const bySlug = new Map(items.map((i) => [i.slug, i]));
  return SLOT_ORDER.map((s) => set.slots[s]).flatMap((slug) => (slug && bySlug.get(slug) ? [bySlug.get(slug)!] : []));
}

/** A loadout wearing every item of the pack (previews only). */
export function packLoadout(items: CatalogItem[], me: Me): Loadout {
  return {
    user_id: me.id,
    version: 0,
    slots: Object.fromEntries(items.map((it) => [it.slots[0] as SlotKey, { item: it.slug, kind: it.kind, revision: it.revision, render: it.render }])),
  };
}

function backdrop(colors: string[] | undefined) {
  const [a, b] = colors?.length ? colors : ["#818cf8", "#22d3ee"];
  return {
    background: `radial-gradient(90% 70% at 15% 10%, color-mix(in oklab, ${a} 40%, transparent), transparent 65%), radial-gradient(80% 70% at 95% 95%, color-mix(in oklab, ${b ?? a} 32%, transparent), transparent 60%), #0b0d12`,
  };
}

/** Mini profile card wearing the pack (frame, effect, nameplate, avatar). */
function ProfileMock({ look, me, play, className }: { look: Loadout; me: Me; play: boolean; className?: string }) {
  const t = useT();
  return (
    <ProfileDecor loadout={look} play={play} loop className={cn("overflow-hidden rounded-2xl bg-glitch-surface ring-1 ring-white/10", className)}>
      <div className="h-16" style={backdrop(look.slots["nameplate.base"]?.render.colors)} />
      <div className="-mt-9 space-y-2 px-4 pb-4">
        <DecoratedAvatar loadout={look} size={64} animate={play ? "always" : "never"}>
          <UserAvatar name={me.name} dicebearSeed={me.seed} size="xl" />
        </DecoratedAvatar>
        <Nameplate loadout={look} animate={play ? "always" : "never"} className="w-full px-2.5 py-1.5">
          <span className="block truncate text-sm font-semibold text-glitch-text">{me.name}</span>
          <span className="block text-[11px] text-glitch-muted">{t("cosmetics.shop.online")}</span>
        </Nameplate>
      </div>
    </ProfileDecor>
  );
}

/** One pack in the grid: its artwork worn by the viewer, name, size and price. */
export function PackCard({ pack, me, label, onOpen }: { pack: Pack; me: Me; label: (b: Bilingual) => string; onOpen: () => void }) {
  const t = useT();
  const fmt = useFormat();
  const [hover, setHover] = useState(false);
  const look = packLoadout(pack.items, me);
  const priced = pack.set.acquire?.type === "PRICE" && pack.set.price;
  return (
    <li>
      <button
        type="button"
        onClick={onOpen}
        onMouseEnter={() => setHover(true)}
        onMouseLeave={() => setHover(false)}
        onFocus={() => setHover(true)}
        onBlur={() => setHover(false)}
        className="group relative block aspect-square w-full overflow-hidden rounded-2xl text-left ring-1 ring-white/10 transition hover:-translate-y-0.5 hover:ring-glitch-accent/50 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none motion-reduce:transition-none"
        style={backdrop(pack.col?.colors)}
        data-testid="pack-card"
      >
        <span className="pointer-events-none absolute top-[14%] left-[8%] z-10 origin-center scale-90" aria-hidden>
          <DecoratedAvatar loadout={look} size={72} animate={hover ? "always" : "never"}>
            <UserAvatar name={me.name} dicebearSeed={me.seed} size="xl" />
          </DecoratedAvatar>
        </span>
        <span className="pointer-events-none absolute top-[8%] -right-[6%] w-[58%] rotate-[8deg] opacity-95 transition group-hover:rotate-[5deg]" aria-hidden>
          <ProfileMock look={look} me={me} play={hover} />
        </span>
        <span className="absolute inset-x-0 bottom-0 z-20 bg-linear-to-t from-black/85 via-black/55 to-transparent px-4 pt-10 pb-3.5">
          <span className="block truncate font-semibold text-white">{label(pack.set.name)}</span>
          <span className="mt-0.5 flex items-center gap-2 text-sm font-semibold">
            <span className="font-normal text-white/70">{t("cosmetics.shop.packSize", { n: pack.items.length })}</span>
            <span className="text-white/40" aria-hidden>·</span>
            {priced ? (
              pack.set.price_coins ? (
                <CoinPrice coins={pack.set.price_coins} className="text-amber-200" />
              ) : (
                <span className="text-white">{fmt.money(pack.set.price!.amount_minor, pack.set.price!.currency)}</span>
              )
            ) : (
              <span className="text-emerald-300">{t("cosmetics.shop.free")}</span>
            )}
          </span>
        </span>
      </button>
    </li>
  );
}

/**
 * Pack details: the chosen item large on the left with the pack's items to
 * pick from, price and actions; on the right the whole pack worn on a profile
 * card and a chat message.
 */
export function PackDialog({
  pack,
  me,
  label,
  owned,
  wearing,
  busy,
  onOpenChange,
  onWearPack,
  onClaimItem,
  onEquipItem,
}: {
  pack: Pack | null;
  me: Me;
  label: (b: Bilingual) => string;
  owned: Set<string>;
  wearing: (it: CatalogItem) => boolean;
  busy: boolean;
  onOpenChange: (open: boolean) => void;
  onWearPack: (p: Pack, missing: boolean) => void;
  onClaimItem: (it: CatalogItem) => void;
  onEquipItem: (it: CatalogItem) => void;
}) {
  const t = useT();
  const fmt = useFormat();
  const [pick, setPick] = useState<string | null>(null);
  const [n, setN] = useState(0);
  const sel = pack?.items.find((i) => i.slug === pick) ?? pack?.items[0];
  const look = pack ? packLoadout(pack.items, me) : null;
  const allOwned = !!pack && pack.items.every((i) => owned.has(i.slug));
  const priced = !!pack && pack.set.acquire?.type === "PRICE" && !!pack.set.price && !allOwned;

  return (
    <Dialog
      open={pack !== null}
      onOpenChange={(o) => {
        if (!o) setPick(null);
        onOpenChange(o);
      }}
    >
      <DialogContent className="max-h-[92dvh] gap-0 overflow-y-auto p-0 sm:max-w-5xl md:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] md:overflow-hidden" data-testid="pack-dialog">
        {pack && sel && look ? (
          <>
            <div className="flex min-w-0 flex-col gap-4 bg-glitch-surface p-6">
              <div className="relative h-52 overflow-hidden rounded-2xl" style={backdrop(pack.col?.colors)}>
                <div className="absolute inset-0 grid scale-150 place-items-center">
                  <div className="h-36 w-56">
                    <ItemPreview key={`${sel.slug}-${n}`} item={sel} me={me} playing compact />
                  </div>
                </div>
              </div>
              <div>
                <DialogTitle className="font-display text-2xl font-bold">{label(pack.set.name)}</DialogTitle>
                <DialogDescription>{t("cosmetics.shop.packIncludes", { n: pack.items.length })}</DialogDescription>
              </div>
              <div role="radiogroup" aria-label={t("cosmetics.shop.packIncludes", { n: pack.items.length })} className="flex flex-wrap gap-2">
                {pack.items.map((it) => (
                  <button
                    key={it.slug}
                    type="button"
                    role="radio"
                    aria-checked={it.slug === sel.slug}
                    aria-label={label(it.name)}
                    onClick={() => setPick(it.slug)}
                    className={cn(
                      "relative size-14 overflow-hidden rounded-xl ring-2 transition focus-visible:outline-none",
                      it.slug === sel.slug ? "ring-glitch-accent" : "ring-transparent hover:ring-white/30",
                    )}
                    style={backdrop(pack.col?.colors)}
                  >
                    <span className="pointer-events-none absolute top-1/2 left-1/2 h-36 w-56 -translate-x-1/2 -translate-y-1/2 scale-[0.4]" aria-hidden>
                      <ItemPreview item={it} me={me} playing={false} compact />
                    </span>
                    {owned.has(it.slug) ? (
                      <span className="absolute right-0.5 bottom-0.5 grid size-4 place-items-center rounded-full bg-glitch-success text-glitch-bg">
                        <Check className="size-3" aria-hidden />
                      </span>
                    ) : null}
                  </button>
                ))}
              </div>
              <p className="text-sm">
                <span className="font-semibold text-glitch-text">{label(sel.name)}</span>
                <span className="text-glitch-muted"> · {t(`cosmetics.slot.${sel.slots[0]}`)} · {t(`cosmetics.rarity.${sel.rarity}`)}</span>
              </p>
              <div className="mt-auto space-y-2">
                <p className="flex items-baseline gap-2 text-lg font-bold">
                  {pack.set.acquire?.type === "PRICE" && pack.set.price ? (
                    pack.set.price_coins ? (
                      <>
                        <CoinPrice coins={pack.set.price_coins} className="text-amber-200" />
                        <span className="text-xs font-normal text-glitch-muted">≈ {fmt.money(pack.set.price.amount_minor, pack.set.price.currency)}</span>
                      </>
                    ) : (
                      fmt.money(pack.set.price.amount_minor, pack.set.price.currency)
                    )
                  ) : (
                    <span className="text-emerald-300">{t("cosmetics.shop.free")}</span>
                  )}
                </p>
                {priced && pack.set.price_coins ? (
                  <BuyPackButton pack={pack.set.slug} name={label(pack.set.name)} coins={pack.set.price_coins} onBought={() => onWearPack(pack, false)} />
                ) : priced ? (
                  <p className="rounded-lg bg-glitch-surface-2 px-3 py-2.5 text-center text-sm text-glitch-muted">{t("cosmetics.comingSoon")}</p>
                ) : (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => onWearPack(pack, !allOwned)}
                    className={cn(buttonVariants({ size: "lg" }), "w-full gap-2 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}
                    data-testid="pack-wear"
                  >
                    {busy ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Sparkles className="size-4" aria-hidden />}
                    {allOwned ? t("cosmetics.applySet") : t("cosmetics.claimSet")}
                  </button>
                )}
                <div className="flex gap-2">
                  {owned.has(sel.slug) ? (
                    <button
                      type="button"
                      disabled={busy || wearing(sel)}
                      onClick={() => onEquipItem(sel)}
                      className={cn(buttonVariants({ variant: "outline" }), "flex-1")}
                    >
                      {wearing(sel) ? t("cosmetics.wearing") : t("cosmetics.shop.wearItem", { name: label(sel.name) })}
                    </button>
                  ) : sel.acquire.type !== "PACK_ONLY" && !priced ? (
                    <button type="button" disabled={busy} onClick={() => onClaimItem(sel)} className={cn(buttonVariants({ variant: "outline" }), "flex-1 gap-1.5")}>
                      <Gift className="size-4" aria-hidden /> {t("cosmetics.claimFree")}
                    </button>
                  ) : null}
                  <button
                    type="button"
                    onClick={() => {
                      setN((x) => x + 1);
                      if (sel.render.cinematic || sel.render.shake) {
                        previewTrigger({ kind: "entrance", user_id: me.id, community_id: "preview", render: sel.render, preview_name: me.name, preview_seed: me.seed });
                      }
                    }}
                    aria-label={t("cosmetics.replay")}
                    className={buttonVariants({ variant: "outline", size: "icon" })}
                  >
                    <RotateCcw className="size-4" aria-hidden />
                  </button>
                </div>
              </div>
            </div>

            <div className="relative hidden min-h-[34rem] overflow-hidden md:block" style={backdrop(pack.col?.colors)}>
              {pack.col ? (
                <span className="absolute top-5 left-5 z-10 rounded-lg bg-black/45 px-3 py-1.5 text-sm font-medium text-white backdrop-blur">
                  {label(pack.col.name)}
                </span>
              ) : null}
              <div className="absolute inset-0 grid place-items-center p-10">
                <div className="relative w-full max-w-md">
                  <ProfileMock look={look} me={me} play className="w-72" />
                  <div className="absolute -right-2 -bottom-16 w-80 rounded-2xl bg-glitch-surface/95 p-4 shadow-2xl ring-1 ring-white/10 backdrop-blur">
                    <div className="flex gap-3">
                      <DecoratedAvatar loadout={look} size={40} animate="always">
                        <UserAvatar name={me.name} dicebearSeed={me.seed} size="md" />
                      </DecoratedAvatar>
                      <div className="min-w-0">
                        <p className="text-sm">
                          <span className="font-semibold text-glitch-text">{me.name}</span>{" "}
                          <span className="text-xs text-glitch-muted">{t("cosmetics.shop.now")}</span>
                        </p>
                        <p className="text-sm text-glitch-text/85">{t("cosmetics.shop.sampleMessage")}</p>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
