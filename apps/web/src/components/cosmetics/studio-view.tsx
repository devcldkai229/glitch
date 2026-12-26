"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { Loader2, Lock, Play, RotateCcw, Sparkles, Store, X } from "lucide-react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { ErrorState } from "@/components/common/states";
import { DecoratedAvatar, Nameplate, ProfileDecor } from "@/components/cosmetics/decorations";
import { EffectPreviewDialog } from "@/components/cosmetics/effect-preview";
import { ItemPreview } from "@/components/cosmetics/item-preview";
import { themeStyle, useBilingual, useMe } from "@/components/cosmetics/shop-view";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { buttonVariants } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import {
  setCosmeticPrefs,
  useApplySet,
  useCatalog,
  useClaim,
  useCosmeticPrefs,
  useInventory,
  useMyLoadout,
  useSetLoadout,
} from "@/hooks/cosmetics/use-cosmetics";
import { useMotionBudget } from "@/hooks/use-motion-budget";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { pixelScale } from "@/lib/cosmetics/sprite-math";
import { SLOT_ORDER, type CatalogItem, type Loadout, type SlotKey } from "@/lib/cosmetics/types";
import { previewTrigger } from "@/lib/cosmetics/triggers";
import { cn } from "@/lib/utils";
import { BuyPackButton } from "@/components/cosmetics/buy-pack";

type Draft = Partial<Record<SlotKey, string | null>>;

function Replay({ asset, nonce }: { asset: string | undefined; nonce: number }) {
  const sheet = useSheet(asset);
  const [doneFor, setDoneFor] = useState(-1);
  if (!asset || !sheet || nonce === 0 || doneFor === nonce) return null;
  return (
    <span className="pointer-events-none absolute top-1/2 left-1/2 z-30 -translate-x-1/2 -translate-y-1/2" aria-hidden>
      <Sprite key={nonce} asset={asset} mode="once" scale={pixelScale(sheet, 220)} onDone={() => setDoneFor(nonce)} />
    </span>
  );
}

/**
 * Decorate Studio (GL-ADR-034): build a look slot by slot from what you own
 * (live preview on your profile card, member row and a chat message), or
 * apply a GLITCH Decorated set in one atomic step.
 */
export function StudioView() {
  const t = useT();
  const fmt = useFormat();
  const name = useBilingual();
  const me = useMe();
  const motion = useMotionBudget();
  const prefs = useCosmeticPrefs();
  const catalog = useCatalog();
  const inventory = useInventory();
  const mine = useMyLoadout();
  const setLoadout = useSetLoadout();
  const applySet = useApplySet();
  const claim = useClaim();
  const [tab, setTab] = useState<"build" | "sets">("build");
  const [active, setActive] = useState<SlotKey>("avatar.frame");
  const [draft, setDraft] = useState<Draft>({});
  const [replay, setReplay] = useState<{ kind: "entrance" | "first"; n: number }>({ kind: "entrance", n: 0 });
  const [previewing, setPreviewing] = useState<CatalogItem | null>(null);
  const owned = inventory.data ?? new Set<string>();
  const saved = mine.data;
  const items = useMemo(() => new Map((catalog.data?.items ?? []).map((i) => [i.slug, i])), [catalog.data]);
  const busy = setLoadout.isPending || applySet.isPending || claim.isPending;
  const dirty = Object.keys(draft).length > 0;

  // What the preview shows: saved loadout with the draft on top.
  const preview: Loadout = useMemo(() => {
    const slots: Loadout["slots"] = { ...(saved?.slots ?? {}) };
    for (const [slot, slug] of Object.entries(draft) as [SlotKey, string | null][]) {
      if (!slug) delete slots[slot];
      else {
        const it = items.get(slug);
        if (it) slots[slot] = { item: it.slug, kind: it.kind, revision: it.revision, render: it.render };
      }
    }
    return { user_id: me.id, version: saved?.version ?? 0, slots };
  }, [saved, draft, items, me.id]);

  const forSlot = (slot: SlotKey) => (catalog.data?.items ?? []).filter((i) => i.slots.includes(slot));
  const current = (slot: SlotKey) => preview.slots[slot]?.item;

  // Equipped slots keep the revision they were equipped with; when GLITCH or a
  // designer ships new art (or a premium intro), offer the update explicitly.
  const outdated = SLOT_ORDER.filter((slot) => {
    const eq = saved?.slots?.[slot];
    const it = eq ? items.get(eq.item) : undefined;
    return Boolean(eq && it && it.revision > eq.revision && it.status !== "REVOKED");
  });
  const updateAll = () =>
    setLoadout.mutate(
      { expected_version: saved?.version ?? 0, slots: Object.fromEntries(outdated.map((slot) => [slot, saved!.slots[slot]!.item])) },
      {
        onSuccess: () => toast.success(t("cosmetics.studio.updated")),
        onError: (e) => toast.error(e instanceof BffError && e.code === "VERSION_CONFLICT" ? t("cosmetics.errors.conflict") : t("cosmetics.errors.generic")),
      },
    );

  const save = () =>
    setLoadout.mutate(
      { expected_version: saved?.version ?? 0, slots: draft },
      {
        onSuccess: () => {
          setDraft({});
          toast.success(t("cosmetics.studio.saved"));
        },
        onError: (e) => toast.error(e instanceof BffError && e.code === "VERSION_CONFLICT" ? t("cosmetics.errors.conflict") : t("cosmetics.errors.generic")),
      },
    );

  const wearSet = async (slug: string, missing: boolean) => {
    try {
      if (missing) await claim.mutateAsync({ set: slug });
      await applySet.mutateAsync({ set: slug, expected_version: saved?.version ?? 0 });
      setDraft({});
      toast.success(t("cosmetics.studio.saved"));
    } catch (e) {
      toast.error(e instanceof BffError && e.code === "VERSION_CONFLICT" ? t("cosmetics.errors.conflict") : t("cosmetics.errors.generic"));
    }
  };

  const pick = (it: CatalogItem) => {
    // Not owned yet: show it large instead of doing nothing.
    if (!owned.has(it.slug)) {
      setPreviewing(it);
      return;
    }
    // One-shot effects play right away in the preview on the right.
    if (active === "community.entrance") {
      if (it.render.cinematic || it.render.shake) {
        previewTrigger({ kind: "entrance", user_id: me.id, community_id: "preview", render: it.render, preview_name: me.name, preview_seed: me.seed });
      } else setReplay((r) => ({ kind: "entrance", n: r.n + 1 }));
    }
    if (active === "message.first") setReplay((r) => ({ kind: "first", n: r.n + 1 }));
    setDraft((d) => {
      const next = { ...d, [active]: it.slug };
      if (saved?.slots?.[active]?.item === it.slug) delete next[active];
      return next;
    });
  };
  const clear = (slot: SlotKey) =>
    setDraft((d) => {
      const next = { ...d, [slot]: null };
      if (!saved?.slots?.[slot]) delete next[slot];
      return next;
    });

  if (catalog.isError) {
    return <ErrorState title={t("cosmetics.errors.load")} description={t("states.errorBody")} onRetry={() => void catalog.refetch()} />;
  }

  const entranceAsset = preview.slots["community.entrance"]?.render.asset;
  const firstAsset = preview.slots["message.first"]?.render.asset;

  return (
    <main data-motion={motion} className="relative min-w-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-[1500px] px-4 py-6 sm:px-6 lg:px-10 lg:py-8">
        <header className="mb-6 flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <h1 className="font-display text-3xl font-bold tracking-tight text-glitch-text">{t("cosmetics.studio.title")}</h1>
            <p className="mt-1 text-glitch-muted">{t("cosmetics.studio.subtitle")}</p>
          </div>
          <Link href="/app/shop" className={cn(buttonVariants({ variant: "outline" }), "gap-1.5 self-start")}>
            <Store className="size-4" aria-hidden /> {t("cosmetics.studio.toShop")}
          </Link>
        </header>

        <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_420px]">
          <div className="min-w-0 space-y-5">
            <div role="tablist" aria-label={t("cosmetics.studio.title")} className="inline-flex rounded-xl bg-glitch-surface p-1 ring-1 ring-glitch-border">
              {(["build", "sets"] as const).map((k) => (
                <button
                  key={k}
                  type="button"
                  role="tab"
                  aria-selected={tab === k}
                  onClick={() => setTab(k)}
                  className={cn(
                    "rounded-lg px-4 py-1.5 text-sm font-medium transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
                    tab === k ? "bg-glitch-accent text-glitch-bg" : "text-glitch-muted hover:text-glitch-text",
                  )}
                >
                  {t(`cosmetics.studio.tab.${k}`)}
                </button>
              ))}
            </div>

            {catalog.isPending ? (
              <div className="h-96 animate-pulse rounded-2xl bg-glitch-surface motion-reduce:animate-none" aria-hidden />
            ) : tab === "build" ? (
              <div className="space-y-4">
                <ul className="grid grid-cols-2 gap-2 sm:grid-cols-4 xl:grid-cols-7" aria-label={t("cosmetics.studio.slots")}>
                  {SLOT_ORDER.map((slot) => {
                    const it = current(slot) ? items.get(current(slot)!) : undefined;
                    return (
                      <li key={slot}>
                        <button
                          type="button"
                          aria-pressed={active === slot}
                          onClick={() => setActive(slot)}
                          className={cn(
                            "flex h-full w-full flex-col items-start gap-1 rounded-xl p-2.5 text-left ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
                            active === slot ? "bg-glitch-accent/10 ring-glitch-accent" : "bg-glitch-surface ring-glitch-border hover:ring-glitch-accent/40",
                          )}
                        >
                          <span className="text-[11px] font-medium text-glitch-muted">{t(`cosmetics.slot.${slot}`)}</span>
                          <span className="line-clamp-2 text-xs font-semibold text-glitch-text">{it ? name(it.name) : t("cosmetics.studio.empty")}</span>
                          {draft[slot] !== undefined ? <span className="text-[10px] text-glitch-warning">{t("cosmetics.studio.changed")}</span> : null}
                        </button>
                      </li>
                    );
                  })}
                </ul>
                <div className="flex items-center justify-between gap-3">
                  <h2 className="font-display text-lg font-semibold text-glitch-text">{t(`cosmetics.slot.${active}`)}</h2>
                  {current(active) ? (
                    <button type="button" onClick={() => clear(active)} className={cn(buttonVariants({ size: "sm", variant: "ghost" }), "gap-1")}>
                      <X className="size-3.5" aria-hidden /> {t("cosmetics.studio.remove")}
                    </button>
                  ) : null}
                </div>
                <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4">
                  {forSlot(active).map((it) => {
                    const has = owned.has(it.slug);
                    const on = current(active) === it.slug;
                    const col = catalog.data?.collections.find((c) => c.slug === it.collection);
                    return (
                      <li key={it.slug}>
                        <button
                          type="button"
                          onClick={() => pick(it)}
                          aria-pressed={on}
                          className={cn(
                            "group relative flex w-full flex-col overflow-hidden rounded-xl text-left ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
                            on ? "ring-2 ring-glitch-accent" : "ring-glitch-border hover:ring-glitch-accent/40",
                            !has && "cursor-zoom-in",
                          )}
                        >
                          <span className="relative block h-32" style={themeStyle(col?.colors)}>
                            <ItemPreview item={it} me={me} playing={on} compact />
                            {!has ? (
                              <span className="absolute inset-0 z-30 grid place-items-end justify-center bg-glitch-bg/45 pb-2 text-xs font-medium text-glitch-text">
                                <span className="inline-flex items-center gap-1">
                                  <Lock className="size-3.5" aria-hidden /> {t("cosmetics.studio.notOwned")}
                                </span>
                              </span>
                            ) : null}
                          </span>
                          <span className="block truncate bg-glitch-surface px-2.5 py-2 text-xs font-semibold text-glitch-text">{name(it.name)}</span>
                        </button>
                      </li>
                    );
                  })}
                </ul>
                {forSlot(active).some((i) => !owned.has(i.slug)) ? (
                  <p className="text-xs text-glitch-muted">
                    {t("cosmetics.studio.getMore")}{" "}
                    <Link href="/app/shop" className="font-medium text-glitch-accent hover:underline">
                      {t("cosmetics.studio.toShop")}
                    </Link>
                  </p>
                ) : null}
              </div>
            ) : (
              <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                {(catalog.data?.sets ?? []).map((s) => {
                  const col = catalog.data?.collections.find((c) => c.slug === s.collection);
                  const slugs = Object.values(s.slots) as string[];
                  const missing = slugs.filter((x) => !owned.has(x)).length;
                  const look: Loadout = {
                    user_id: me.id,
                    version: 0,
                    slots: Object.fromEntries(
                      Object.entries(s.slots).map(([slot, slug]) => {
                        const it = items.get(slug as string);
                        return [slot, it ? { item: it.slug, kind: it.kind, revision: it.revision, render: it.render } : undefined];
                      }),
                    ),
                  };
                  return (
                    <li key={s.slug} className="overflow-hidden rounded-2xl ring-1 ring-glitch-border">
                      <div className="grid h-36 place-items-center" style={themeStyle(col?.colors)}>
                        <DecoratedAvatar loadout={look} size={56}>
                          <UserAvatar name={me.name} dicebearSeed={me.seed} size="lg" />
                        </DecoratedAvatar>
                      </div>
                      <div className="space-y-2 bg-glitch-surface p-3">
                        <Nameplate loadout={look} className="px-2 py-1">
                          <span className="block truncate text-sm font-semibold text-glitch-text">{name(s.name)}</span>
                        </Nameplate>
                        <p className="text-xs text-glitch-muted">
                          {missing ? t("cosmetics.studio.setMissing", { n: missing }) : t("cosmetics.studio.setOwned")}
                        </p>
                        {missing && s.acquire?.type === "PRICE" && s.price && s.price_coins ? (
                          <BuyPackButton pack={s.slug} name={name(s.name)} coins={s.price_coins} size="sm" onBought={() => void wearSet(s.slug, false)} />
                        ) : missing && s.acquire?.type === "PRICE" && s.price ? (
                          <p className="flex items-center justify-between rounded-md bg-glitch-surface-2 px-2.5 py-1.5 text-xs">
                            <span className="font-semibold text-glitch-accent">{fmt.money(s.price.amount_minor, s.price.currency)}</span>
                            <span className="text-glitch-muted">{t("cosmetics.comingSoon")}</span>
                          </p>
                        ) : (
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => void wearSet(s.slug, missing > 0)}
                            className={cn(buttonVariants({ size: "sm" }), "w-full gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}
                          >
                            <Sparkles className="size-3.5" aria-hidden /> {missing ? t("cosmetics.claimSet") : t("cosmetics.applySet")}
                          </button>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </div>

          <aside className="space-y-4 lg:sticky lg:top-6 lg:self-start" aria-label={t("cosmetics.studio.preview")}>
            {outdated.length > 0 && !dirty ? (
              <div className="flex items-center justify-between gap-3 rounded-2xl bg-amber-400/10 p-3 ring-1 ring-amber-300/30">
                <p className="text-sm text-amber-100">{t("cosmetics.studio.updateAvailable", { n: outdated.length })}</p>
                <button type="button" disabled={busy} onClick={updateAll} className={cn(buttonVariants({ size: "sm" }), "shrink-0 bg-amber-400 text-glitch-bg hover:bg-amber-300")}>
                  {t("cosmetics.studio.update")}
                </button>
              </div>
            ) : null}
            <p className="text-xs font-semibold tracking-wide text-glitch-muted uppercase">{t("cosmetics.studio.preview")}</p>
            <div className="relative">
              <ProfileDecor loadout={preview}>
                <div className="h-20 bg-linear-to-br from-glitch-accent/30 via-glitch-surface-2 to-glitch-surface" />
                <div className="-mt-10 px-5 pb-5">
                  <DecoratedAvatar loadout={preview} size={80} animate="always">
                    <UserAvatar name={me.name} dicebearSeed={me.seed} size="xl" className="ring-4 ring-glitch-surface" />
                  </DecoratedAvatar>
                  <p className="mt-2 font-display text-xl font-semibold text-glitch-text">{me.name}</p>
                  <p className="text-sm text-glitch-muted">{t("cosmetics.studio.previewNote")}</p>
                </div>
              </ProfileDecor>
              {replay.kind === "entrance" ? <Replay asset={entranceAsset} nonce={replay.n} /> : null}
            </div>
            <div className="rounded-2xl bg-glitch-surface p-3 ring-1 ring-glitch-border/60">
              <p className="mb-2 text-[11px] font-semibold tracking-wide text-glitch-muted uppercase">{t("cosmetics.studio.memberList")}</p>
              <Nameplate loadout={preview} animate="always" className="flex items-center gap-2.5 px-2 py-1.5">
                <DecoratedAvatar loadout={preview} size={32}>
                  <UserAvatar name={me.name} dicebearSeed={me.seed} size="sm" status="online" />
                </DecoratedAvatar>
                <span className="text-sm font-medium text-glitch-text">{me.name}</span>
              </Nameplate>
            </div>
            <div className="relative rounded-2xl bg-glitch-surface p-3 ring-1 ring-glitch-border/60">
              <p className="mb-2 text-[11px] font-semibold tracking-wide text-glitch-muted uppercase">{t("cosmetics.studio.chat")}</p>
              <div className="relative flex gap-3">
                <span className="relative">
                  <DecoratedAvatar loadout={preview} size={40}>
                    <UserAvatar name={me.name} dicebearSeed={me.seed} size="md" />
                  </DecoratedAvatar>
                  {replay.kind === "first" ? <Replay asset={firstAsset} nonce={replay.n} /> : null}
                </span>
                <div>
                  <p className="text-sm font-semibold text-glitch-text">{me.name}</p>
                  <p className="text-sm text-glitch-text/85">{t("cosmetics.studio.sampleMessage")}</p>
                </div>
              </div>
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                disabled={!entranceAsset}
                onClick={() => {
                  const entrance = preview.slots["community.entrance"];
                  // Premium entrances (GL-ADR-036) play their real full-screen intro.
                  if (entrance && (entrance.render.cinematic || entrance.render.shake)) {
                    previewTrigger({ kind: "entrance", user_id: me.id, community_id: "preview", render: entrance.render, preview_name: me.name, preview_seed: me.seed });
                  } else {
                    setReplay((r) => ({ kind: "entrance", n: r.n + 1 }));
                  }
                }}
                className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}
              >
                <Play className="size-3.5" aria-hidden /> {t("cosmetics.studio.playEntrance")}
              </button>
              <button
                type="button"
                disabled={!firstAsset}
                onClick={() => setReplay((r) => ({ kind: "first", n: r.n + 1 }))}
                className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}
              >
                <Play className="size-3.5" aria-hidden /> {t("cosmetics.studio.playFirst")}
              </button>
            </div>
            {dirty ? (
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={busy}
                  onClick={save}
                  className={cn(buttonVariants(), "flex-1 gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}
                >
                  {busy ? <Loader2 className="size-4 animate-spin" aria-hidden /> : null} {t("cosmetics.studio.save")}
                </button>
                <button type="button" onClick={() => setDraft({})} className={cn(buttonVariants({ variant: "outline" }), "gap-1.5")}>
                  <RotateCcw className="size-4" aria-hidden /> {t("cosmetics.studio.undo")}
                </button>
              </div>
            ) : null}
            <div className="space-y-3 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border/60">
              <p className="text-sm font-semibold text-glitch-text">{t("cosmetics.prefs.title")}</p>
              <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
                {t("cosmetics.prefs.showOthers")}
                <Switch checked={prefs.showOthers} onCheckedChange={(v) => setCosmeticPrefs({ showOthers: v })} />
              </label>
              <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
                {t("cosmetics.prefs.playEffects")}
                <Switch checked={prefs.playEffects} onCheckedChange={(v) => setCosmeticPrefs({ playEffects: v })} />
              </label>
              <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
                {t("cosmetics.prefs.allowShake")}
                <Switch checked={prefs.allowShake} onCheckedChange={(v) => setCosmeticPrefs({ allowShake: v })} />
              </label>
              <p className="text-xs text-glitch-muted">{t("cosmetics.prefs.note")}</p>
            </div>
          </aside>
        </div>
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
