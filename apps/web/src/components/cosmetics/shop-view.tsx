"use client";

import Link from "next/link";
import { useMemo, useState, type CSSProperties } from "react";
import { Check, Gift, Loader2, Palette, Sparkles } from "lucide-react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { ErrorState } from "@/components/common/states";
import { DecoratedAvatar, Nameplate } from "@/components/cosmetics/decorations";
import { EffectPreviewDialog } from "@/components/cosmetics/effect-preview";
import { ItemPreview, type Me } from "@/components/cosmetics/item-preview";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { buttonVariants } from "@/components/ui/button";
import { useShell } from "@/hooks/bff/use-shell";
import { useApplySet, useCatalog, useClaim, useInventory, useMyLoadout, useSetLoadout } from "@/hooks/cosmetics/use-cosmetics";
import { useMotionBudget } from "@/hooks/use-motion-budget";
import { useFormat, useLocale, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { pixelScale } from "@/lib/cosmetics/sprite-math";
import type { Bilingual, CatalogCollection, CatalogItem, Loadout, SlotKey } from "@/lib/cosmetics/types";
import { SLOT_ORDER } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

export function useBilingual() {
  const locale = useLocale();
  return (b: Bilingual) => (locale === "vi" ? b.vi : b.en) || b.en;
}

export function useMe(): Me {
  const me = useShell().data?.me;
  return { id: me?.id ?? "me", name: me?.displayName ?? "You", seed: me?.avatarSeed ?? null };
}

const RARITY_CLASS: Record<string, string> = {
  COMMON: "bg-glitch-surface-2 text-glitch-muted",
  RARE: "bg-sky-500/15 text-sky-300",
  EPIC: "bg-violet-500/15 text-violet-300",
  LEGENDARY: "bg-amber-500/15 text-amber-300",
};

export function themeStyle(colors: string[] | undefined): CSSProperties {
  const [a, b] = colors?.length ? colors : ["#818cf8", "#22d3ee"];
  return {
    background: `radial-gradient(120% 90% at 20% 0%, color-mix(in oklab, ${a} 34%, transparent), transparent 60%), radial-gradient(90% 80% at 100% 100%, color-mix(in oklab, ${b ?? a} 22%, transparent), transparent 60%), var(--glitch-surface)`,
  };
}

function ItemCard({
  item,
  me,
  owned,
  equipped,
  collection,
  onClaim,
  onEquip,
  onPreview,
  busy,
}: {
  item: CatalogItem;
  me: Me;
  owned: boolean;
  equipped: boolean;
  collection?: CatalogCollection;
  onClaim: () => void;
  onEquip: () => void;
  onPreview: () => void;
  busy: boolean;
}) {
  const t = useT();
  const name = useBilingual();
  const [hover, setHover] = useState(false);
  return (
    <li
      className="group flex flex-col overflow-hidden rounded-2xl ring-1 ring-glitch-border/70 transition hover:ring-glitch-accent/40 focus-within:ring-glitch-accent/60"
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
      onFocus={() => setHover(true)}
      onBlur={() => setHover(false)}
    >
      <div className="relative h-40" style={themeStyle(collection?.colors)}>
        <button
          type="button"
          onClick={onPreview}
          aria-label={t("cosmetics.previewItem", { name: name(item.name) })}
          className="absolute inset-0 z-[25] cursor-zoom-in focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none focus-visible:ring-inset"
        />
        <ItemPreview item={item} me={me} playing={hover} />
        <span className={cn("absolute top-2 left-2 rounded-full px-2 py-0.5 text-[10px] font-semibold tracking-wide uppercase", RARITY_CLASS[item.rarity])}>
          {t(`cosmetics.rarity.${item.rarity}`)}
        </span>
        {item.render.cinematic ? (
          <span className="absolute bottom-2 left-2 rounded-full bg-amber-400/20 px-2 py-0.5 text-[10px] font-semibold tracking-wide text-amber-200 uppercase ring-1 ring-amber-300/40">
            {t("cosmetics.premiumBadge")}
          </span>
        ) : null}
        {equipped ? (
          <span className="absolute top-2 right-2 inline-flex items-center gap-1 rounded-full bg-glitch-success/20 px-2 py-0.5 text-[10px] font-semibold text-glitch-success">
            <Check className="size-3" aria-hidden /> {t("cosmetics.wearing")}
          </span>
        ) : null}
      </div>
      <div className="flex flex-1 flex-col gap-2 bg-glitch-surface p-3">
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold text-glitch-text">{name(item.name)}</p>
          <p className="text-xs text-glitch-muted">{t(`cosmetics.slot.${item.slots[0]}`)}</p>
        </div>
        <div className="mt-auto">
          {owned ? (
            <button
              type="button"
              disabled={busy || equipped}
              onClick={onEquip}
              className={cn(buttonVariants({ size: "sm", variant: "outline" }), "w-full")}
            >
              {equipped ? t("cosmetics.wearing") : t("cosmetics.equip")}
            </button>
          ) : item.acquire.type === "PACK_ONLY" ? (
            <p className="rounded-md bg-glitch-surface-2 px-2 py-1.5 text-center text-xs text-glitch-muted">{t("cosmetics.packOnly")}</p>
          ) : (
            <button
              type="button"
              disabled={busy}
              onClick={onClaim}
              className={cn(buttonVariants({ size: "sm" }), "w-full gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}
            >
              <Gift className="size-3.5" aria-hidden /> {t("cosmetics.claimFree")}
            </button>
          )}
        </div>
      </div>
    </li>
  );
}

function HeroBurst({ asset }: { asset: string }) {
  const sheet = useSheet(asset);
  if (!sheet) return null;
  return (
    <span className="pointer-events-none absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2" aria-hidden>
      <Sprite asset={asset} scale={pixelScale(sheet, 260)} />
    </span>
  );
}

function errorText(t: ReturnType<typeof useT>, err: unknown): string {
  if (err instanceof BffError && err.code === "VERSION_CONFLICT") return t("cosmetics.errors.conflict");
  if (err instanceof BffError && err.code === "NOT_OWNED") return t("cosmetics.errors.notOwned");
  return t("cosmetics.errors.generic");
}

/**
 * Shop (GL-ADR-034): themed collections of real PVFX artwork, previewed on
 * the viewer's own avatar. Launch phase: every item is a free gift; buying
 * with money arrives with the Commerce service.
 */
export function ShopView() {
  const t = useT();
  const name = useBilingual();
  const fmt = useFormat();
  const me = useMe();
  const motion = useMotionBudget();
  const catalog = useCatalog();
  const inventory = useInventory();
  const mine = useMyLoadout();
  const claim = useClaim();
  const setLoadout = useSetLoadout();
  const applySet = useApplySet();
  const [slot, setSlot] = useState<SlotKey | "all">("all");
  const [previewing, setPreviewing] = useState<CatalogItem | null>(null);
  const owned = inventory.data ?? new Set<string>();
  const loadout: Loadout | undefined = mine.data;
  const busy = claim.isPending || setLoadout.isPending || applySet.isPending;

  const cols = useMemo(() => {
    const c = catalog.data;
    if (!c) return [];
    return c.collections.map((col) => {
      // A collection shows its own items and every item its packs bundle
      // (Designer Studio packs may use effects that belong to no collection).
      const inPacks = new Set(c.sets.filter((s) => s.collection === col.slug).flatMap((s) => Object.values(s.slots) as string[]));
      return {
        col,
        items: c.items.filter((i) => (i.collection === col.slug || inPacks.has(i.slug)) && (slot === "all" || i.slots.includes(slot))),
        set: c.sets.find((s) => s.collection === col.slug),
      };
    });
  }, [catalog.data, slot]);
  const featured = cols[0];
  // Every pack of a collection (designer collections may hold several, some priced).
  const packs = (collection: string) => catalog.data?.sets.filter((x) => x.collection === collection) ?? [];

  const doClaim = (body: { items?: string[]; set?: string }, label: string) =>
    claim.mutate(body, {
      onSuccess: (r) => toast.success(r.granted.length ? t("cosmetics.claimed", { name: label, n: r.granted.length }) : t("cosmetics.alreadyOwned")),
      onError: (e) => toast.error(errorText(t, e)),
    });
  const equip = (item: CatalogItem) =>
    setLoadout.mutate(
      { expected_version: loadout?.version ?? 0, slots: { [item.slots[0]]: item.slug } },
      { onSuccess: () => toast.success(t("cosmetics.equipped", { name: name(item.name) })), onError: (e) => toast.error(errorText(t, e)) },
    );
  const wearSet = async (setSlug: string, label: string, missing: boolean) => {
    try {
      if (missing) await claim.mutateAsync({ set: setSlug });
      await applySet.mutateAsync({ set: setSlug, expected_version: loadout?.version ?? 0 });
      toast.success(t("cosmetics.setApplied", { name: label }));
    } catch (e) {
      toast.error(errorText(t, e));
    }
  };

  return (
    <main data-motion={motion} className="min-w-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-[1600px] space-y-10 px-4 py-6 sm:px-6 lg:px-10 lg:py-8">
        <header className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
          <div className="max-w-2xl">
            <p className="flex items-center gap-2 text-sm font-medium text-glitch-accent">
              <Sparkles className="size-4" aria-hidden /> {t("cosmetics.shop.eyebrow")}
            </p>
            <h1 className="mt-2 font-display text-3xl font-bold tracking-tight text-glitch-text sm:text-4xl">{t("cosmetics.shop.title")}</h1>
            <p className="mt-2 text-glitch-muted">{t("cosmetics.shop.subtitle")}</p>
          </div>
          <Link href="/app/profile/decorate" className={cn(buttonVariants({ variant: "outline" }), "gap-1.5 self-start lg:self-auto")}>
            <Palette className="size-4" aria-hidden /> {t("cosmetics.openStudio")}
          </Link>
        </header>

        {catalog.isPending ? (
          <div className="space-y-6" aria-hidden>
            <div className="h-72 animate-pulse rounded-3xl bg-glitch-surface motion-reduce:animate-none" />
            <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
              {Array.from({ length: 8 }, (_, i) => (
                <div key={i} className="h-60 animate-pulse rounded-2xl bg-glitch-surface motion-reduce:animate-none" />
              ))}
            </div>
          </div>
        ) : catalog.isError || !catalog.data ? (
          <ErrorState title={t("cosmetics.errors.load")} description={t("states.errorBody")} onRetry={() => void catalog.refetch()} />
        ) : (
          <>
            {featured?.set ? (
              <section
                aria-labelledby="shop-featured"
                className="relative isolate grid overflow-hidden rounded-3xl ring-1 ring-white/10 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]"
                style={themeStyle(featured.col.colors)}
              >
                <div className="relative z-10 flex flex-col justify-center gap-4 p-6 sm:p-10">
                  <p className="text-xs font-semibold tracking-widest text-glitch-muted uppercase">{t("cosmetics.shop.featured")}</p>
                  <h2 id="shop-featured" className="font-display text-3xl font-bold text-glitch-text sm:text-5xl">{name(featured.col.name)}</h2>
                  <p className="max-w-md text-glitch-text/80">{name(featured.col.description)}</p>
                  <p className="text-xs text-glitch-muted">{t("cosmetics.launchGift")}</p>
                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() =>
                        void wearSet(featured.set!.slug, name(featured.col.name), Object.values(featured.set!.slots).some((s) => !owned.has(s!)))
                      }
                      className={cn(buttonVariants({ size: "lg" }), "gap-2 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}
                    >
                      {busy ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Sparkles className="size-4" aria-hidden />}
                      {t("cosmetics.wearSet")}
                    </button>
                    <Link href="/app/profile/decorate" className={buttonVariants({ size: "lg", variant: "outline" })}>
                      {t("cosmetics.mixYourOwn")}
                    </Link>
                  </div>
                </div>
                <div className="relative grid min-h-72 place-items-center">
                  <HeroBurst asset={catalog.data.items.find((i) => i.slug === featured.set!.slots["community.entrance"])?.render.asset ?? ""} />
                  <div className="relative z-10 flex flex-col items-center gap-14 py-8">
                    <DecoratedAvatar
                      size={80}
                      animate="always"
                      loadout={{
                        user_id: me.id,
                        version: 0,
                        slots: Object.fromEntries(
                          (["avatar.frame", "avatar.aura", "nameplate.base"] as SlotKey[]).map((s) => {
                            const it = catalog.data!.items.find((i) => i.slug === featured.set!.slots[s]);
                            return [s, it ? { item: it.slug, kind: it.kind, revision: it.revision, render: it.render } : undefined];
                          }),
                        ),
                      }}
                    >
                      <UserAvatar name={me.name} dicebearSeed={me.seed} size="xl" />
                    </DecoratedAvatar>
                    <Nameplate
                      animate="always"
                      loadout={{
                        user_id: me.id,
                        version: 0,
                        slots: {
                          "nameplate.base": (() => {
                            const it = catalog.data!.items.find((i) => i.slug === featured.set!.slots["nameplate.base"]);
                            return it ? { item: it.slug, kind: it.kind, revision: it.revision, render: it.render } : undefined;
                          })(),
                        },
                      }}
                      className="w-60 px-3 py-2"
                    >
                      <span className="block truncate text-sm font-semibold text-glitch-text">{me.name}</span>
                    </Nameplate>
                  </div>
                </div>
              </section>
            ) : null}

            <div role="radiogroup" aria-label={t("cosmetics.filterSlot")} className="shelf-scroll -mx-4 flex gap-2 overflow-x-auto px-4 sm:mx-0 sm:flex-wrap sm:px-0">
              {(["all", ...SLOT_ORDER] as const).map((s) => (
                <button
                  key={s}
                  type="button"
                  role="radio"
                  aria-checked={slot === s}
                  onClick={() => setSlot(s)}
                  className={cn(
                    "shrink-0 rounded-full px-3.5 py-1.5 text-sm font-medium ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
                    slot === s ? "bg-glitch-accent text-glitch-bg ring-glitch-accent" : "bg-glitch-surface text-glitch-text ring-glitch-border hover:ring-glitch-accent/50",
                  )}
                >
                  {s === "all" ? t("cosmetics.allItems") : t(`cosmetics.slot.${s}`)}
                </button>
              ))}
            </div>

            {cols.map(({ col, items }) =>
              items.length === 0 ? null : (
                <section key={col.slug} aria-labelledby={`col-${col.slug}`} className="space-y-4">
                  <div className="flex flex-wrap items-end justify-between gap-3">
                    <div className="flex items-center gap-3">
                      <span
                        className="h-10 w-1.5 rounded-full"
                        style={{ background: `linear-gradient(${col.colors[0]}, ${col.colors[1] ?? col.colors[0]})` }}
                        aria-hidden
                      />
                      <div>
                        <h2 id={`col-${col.slug}`} className="font-display text-xl font-semibold text-glitch-text">
                          {name(col.name)}
                        </h2>
                        <p className="text-sm text-glitch-muted">{name(col.description)}</p>
                      </div>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      {packs(col.slug).map((set) => {
                        const fullyOwned = Object.values(set.slots).every((s) => owned.has(s!));
                        const priced = set.acquire?.type === "PRICE" && set.price && !fullyOwned;
                        return priced ? (
                          <span key={set.slug} className="inline-flex items-center gap-2 rounded-lg bg-glitch-surface px-3 py-1.5 text-sm ring-1 ring-glitch-border">
                            <span className="font-medium text-glitch-text">{name(set.name)}</span>
                            <span className="font-semibold text-glitch-accent">{fmt.money(set.price!.amount_minor, set.price!.currency)}</span>
                            <span className="rounded bg-glitch-surface-2 px-1.5 py-0.5 text-[10px] font-semibold tracking-wide text-glitch-muted uppercase">
                              {t("cosmetics.comingSoon")}
                            </span>
                          </span>
                        ) : (
                          <button
                            key={set.slug}
                            type="button"
                            disabled={busy}
                            onClick={() => void wearSet(set.slug, name(set.name), !fullyOwned)}
                            className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}
                          >
                            <Sparkles className="size-3.5" aria-hidden />
                            {set.origin === "DESIGNER" ? `${name(set.name)} · ` : ""}
                            {fullyOwned ? t("cosmetics.applySet") : t("cosmetics.claimSet")}
                          </button>
                        );
                      })}
                    </div>
                  </div>
                  <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-7">
                    {items.map((it) => (
                      <ItemCard
                        key={it.slug}
                        item={it}
                        me={me}
                        collection={col}
                        owned={owned.has(it.slug)}
                        equipped={loadout?.slots?.[it.slots[0]]?.item === it.slug}
                        busy={busy}
                        onClaim={() => doClaim({ items: [it.slug] }, name(it.name))}
                        onEquip={() => equip(it)}
                        onPreview={() => setPreviewing(it)}
                      />
                    ))}
                  </ul>
                </section>
              ),
            )}
            <p className="text-xs text-glitch-muted">{t("cosmetics.credits")}</p>
          </>
        )}
      </div>
      <EffectPreviewDialog
        item={previewing}
        me={me}
        collection={catalog.data?.collections.find((c) => c.slug === previewing?.collection)}
        name={name}
        onOpenChange={(open) => {
          if (!open) setPreviewing(null);
        }}
      />
    </main>
  );
}
