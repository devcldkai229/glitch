"use client";

import { useState } from "react";
import { ImagePlus, Loader2, Play, Plus, RotateCcw, Save } from "lucide-react";
import { toast } from "sonner";

import { useBilingual } from "@/components/cosmetics/shop-view";
import type { Me } from "@/components/cosmetics/item-preview";
import { AssetPicker, AssetTile, Field, PlacementStage, Select, StatusPill, prettyKey } from "@/components/designer/shared";
import { buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useSaveItem, type DesignerItem, type ItemDraft, type Workspace } from "@/hooks/cosmetics/use-designer";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import type { Anchor } from "@/lib/cosmetics/sprite-math";
import { SLOT_ORDER, type SlotKey } from "@/lib/cosmetics/types";
import { previewTrigger } from "@/lib/cosmetics/triggers";
import { cn } from "@/lib/utils";

const RARITIES = ["COMMON", "RARE", "EPIC", "LEGENDARY"] as const;
const ANCHORS: Anchor[] = ["center", "top", "bottom", "left", "right"];

function emptyDraft(asset?: string, collection = ""): ItemDraft {
  return {
    slot: "avatar.frame",
    collection,
    rarity: "RARE",
    name: { en: "", vi: "" },
    render: { asset: asset ?? "", scale: 1, opacity: 1 },
    expected_version: 0,
  };
}

function toDraft(it: DesignerItem): ItemDraft {
  return {
    slug: it.slug,
    slot: it.slots[0] ?? "avatar.frame",
    collection: it.collection,
    rarity: it.rarity,
    name: it.name,
    render: { scale: 1, opacity: 1, ...it.render },
    expected_version: it.version,
  };
}

export function errorMessage(t: ReturnType<typeof useT>, e: unknown): string {
  if (e instanceof BffError) {
    if (e.code === "VERSION_CONFLICT") return t("designer.errors.conflict");
    if (e.code === "NOT_DESIGNER") return t("designer.errors.notDesigner");
    if (e.code === "invalid_input" && e.message) return e.message;
  }
  return t("designer.errors.generic");
}

/** Effects: build one item per slot from an asset, place it on the live surface, save as a draft. */
/** `seedAsset` ("Make an effect" in the library) starts a new draft from that asset; the parent remounts by key. */
export function EffectsTab({ ws, me, seedAsset }: { ws: Workspace; me: Me; seedAsset?: string }) {
  const t = useT();
  const name = useBilingual();
  const save = useSaveItem();
  const [draft, setDraft] = useState<ItemDraft>(() => emptyDraft(seedAsset));
  const [picker, setPicker] = useState(false);
  const [filter, setFilter] = useState<SlotKey | "all">("all");
  const [replay, setReplay] = useState(0);

  const set = (patch: Partial<ItemDraft>) => setDraft((d) => ({ ...d, ...patch }));
  const setRender = (patch: Partial<ItemDraft["render"]>) => setDraft((d) => ({ ...d, render: { ...d.render, ...patch } }));
  const editing = draft.slug ? ws.items.find((i) => i.slug === draft.slug) : undefined;
  const published = editing && editing.status !== "DRAFT";
  const list = ws.items.filter((i) => filter === "all" || i.slots.includes(filter));
  const colors = draft.render.colors ?? [];
  const offset = draft.render.offset ?? [0, 0];
  const ready = draft.render.asset && draft.name.en.trim() && draft.name.vi.trim();
  // Shake and the full-screen intro are for LEGENDARY entrance effects only (server-checked too).
  const legendary = draft.slot === "community.entrance" && draft.rarity === "LEGENDARY";

  const submit = () =>
    save.mutate(
      {
        ...draft,
        render: {
          ...draft.render,
          colors: colors.length ? colors : undefined,
          offset: offset[0] || offset[1] ? offset : undefined,
          shake: legendary ? draft.render.shake : undefined,
          cinematic: legendary ? draft.render.cinematic : undefined,
          scale: draft.render.scale === 1 ? undefined : draft.render.scale,
          opacity: draft.render.opacity === 1 ? undefined : draft.render.opacity,
        },
      },
      {
        onSuccess: (it) => {
          setDraft(toDraft(it));
          toast.success(it.revision > 1 && it.status !== "DRAFT" ? t("designer.effect.savedRevision", { n: it.revision }) : t("designer.effect.saved"));
        },
        onError: (e) => toast.error(errorMessage(t, e)),
      },
    );

  return (
    <div className="grid gap-6 xl:grid-cols-[300px_minmax(0,1fr)]">
      <aside className="space-y-3" aria-label={t("designer.effect.list")}>
        <div className="flex items-center gap-2">
          <Select value={filter} onChange={(e) => setFilter(e.target.value as SlotKey | "all")} aria-label={t("designer.effect.filter")}>
            <option value="all">{t("designer.effect.allSlots")}</option>
            {SLOT_ORDER.map((s) => (
              <option key={s} value={s}>
                {t(`cosmetics.slot.${s}`)}
              </option>
            ))}
          </Select>
          <button type="button" onClick={() => setDraft(emptyDraft())} className={cn(buttonVariants({ size: "sm" }), "shrink-0 gap-1")}>
            <Plus className="size-4" aria-hidden /> {t("designer.effect.new")}
          </button>
        </div>
        {list.length === 0 ? (
          <p className="rounded-xl bg-glitch-surface p-4 text-sm text-glitch-muted ring-1 ring-glitch-border">{t("designer.effect.none")}</p>
        ) : (
          <ul className="max-h-[70vh] space-y-1.5 overflow-y-auto pr-1">
            {list.map((it) => (
              <li key={it.slug}>
                <button
                  type="button"
                  onClick={() => setDraft(toDraft(it))}
                  aria-pressed={draft.slug === it.slug}
                  className={cn(
                    "flex w-full items-center gap-3 rounded-xl p-2 text-left ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
                    draft.slug === it.slug ? "bg-glitch-accent/10 ring-glitch-accent" : "bg-glitch-surface ring-glitch-border hover:ring-glitch-accent/40",
                  )}
                >
                  <span className="w-16 shrink-0">
                    <AssetTile assetKey={it.render.asset} label="" />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-semibold text-glitch-text">{name(it.name)}</span>
                    <span className="block truncate text-[11px] text-glitch-muted">{t(`cosmetics.slot.${it.slots[0]}`)}</span>
                    <span className="mt-1 inline-block">
                      <StatusPill status={it.status} />
                    </span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </aside>

      <section className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_360px]" aria-label={t("designer.effect.editor")}>
        <div className="space-y-3">
          {draft.render.asset ? (
            <PlacementStage
              slot={draft.slot}
              spec={draft.render}
              me={me}
              colors={colors}
              replay={replay}
              onOffset={(o) => setRender({ offset: o })}
            />
          ) : (
            <button
              type="button"
              onClick={() => setPicker(true)}
              className="grid h-72 w-full place-items-center rounded-2xl border-2 border-dashed border-glitch-border text-glitch-muted hover:border-glitch-accent/60 hover:text-glitch-text"
            >
              <span className="flex flex-col items-center gap-2 text-sm">
                <ImagePlus className="size-8" aria-hidden />
                {t("designer.effect.pickFirst")}
              </span>
            </button>
          )}
          <div className="flex flex-wrap gap-2">
            <button type="button" onClick={() => setReplay((n) => n + 1)} disabled={!draft.render.asset} className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}>
              <RotateCcw className="size-3.5" aria-hidden /> {t("cosmetics.replay")}
            </button>
            <button type="button" onClick={() => setRender({ offset: undefined, anchor: undefined })} className={cn(buttonVariants({ size: "sm", variant: "ghost" }))}>
              {t("designer.effect.resetPosition")}
            </button>
          </div>
          {published ? <p className="rounded-lg bg-amber-500/10 px-3 py-2 text-xs text-amber-200">{t("designer.effect.publishedNote")}</p> : null}
        </div>

        <div className="space-y-4 rounded-2xl bg-glitch-surface p-4 ring-1 ring-glitch-border">
          <div className="flex items-center justify-between gap-2">
            <h3 className="font-display text-lg font-semibold text-glitch-text">{draft.slug ? t("designer.effect.edit") : t("designer.effect.new")}</h3>
            {editing ? <StatusPill status={editing.status} /> : null}
          </div>
          <Field label={t("designer.effect.slot")} htmlFor="fx-slot" hint={published ? t("designer.effect.slotLocked") : undefined}>
            <Select id="fx-slot" value={draft.slot} disabled={Boolean(published)} onChange={(e) => set({ slot: e.target.value as SlotKey })}>
              {SLOT_ORDER.map((s) => (
                <option key={s} value={s}>
                  {t(`cosmetics.slot.${s}`)}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("designer.effect.asset")}>
            <button type="button" onClick={() => setPicker(true)} className={cn(buttonVariants({ variant: "outline", size: "sm" }), "w-full justify-start gap-2 truncate")}>
              <ImagePlus className="size-4 shrink-0" aria-hidden />
              <span className="truncate">{draft.render.asset ? (draft.render.asset.startsWith("pvfx/") ? prettyKey(draft.render.asset) : t("designer.effect.uploadedAsset")) : t("designer.effect.chooseAsset")}</span>
            </button>
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("designer.nameEn")} htmlFor="fx-en">
              <Input id="fx-en" value={draft.name.en} maxLength={80} onChange={(e) => set({ name: { ...draft.name, en: e.target.value } })} />
            </Field>
            <Field label={t("designer.nameVi")} htmlFor="fx-vi">
              <Input id="fx-vi" value={draft.name.vi} maxLength={80} onChange={(e) => set({ name: { ...draft.name, vi: e.target.value } })} />
            </Field>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("designer.effect.rarity")} htmlFor="fx-rarity">
              <Select id="fx-rarity" value={draft.rarity} onChange={(e) => set({ rarity: e.target.value as ItemDraft["rarity"] })}>
                {RARITIES.map((r) => (
                  <option key={r} value={r}>
                    {t(`cosmetics.rarity.${r}`)}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t("designer.effect.collection")} htmlFor="fx-col">
              <Select id="fx-col" value={draft.collection} onChange={(e) => set({ collection: e.target.value })}>
                <option value="">{t("designer.effect.noCollection")}</option>
                {ws.collections
                  .filter((c) => c.status !== "RETIRED")
                  .map((c) => (
                    <option key={c.slug} value={c.slug}>
                      {name(c.name)}
                    </option>
                  ))}
              </Select>
            </Field>
          </div>

          <fieldset className="space-y-3">
            <legend className="text-xs font-semibold text-glitch-muted">{t("designer.effect.placement")}</legend>
            <div role="radiogroup" aria-label={t("designer.effect.anchor")} className="flex flex-wrap gap-1">
              {ANCHORS.map((a) => (
                <button
                  key={a}
                  type="button"
                  role="radio"
                  aria-checked={(draft.render.anchor ?? (draft.slot === "profile.effect" ? "bottom" : "center")) === a}
                  onClick={() => setRender({ anchor: a })}
                  className={cn(
                    "rounded-md px-2.5 py-1 text-xs ring-1",
                    (draft.render.anchor ?? (draft.slot === "profile.effect" ? "bottom" : "center")) === a
                      ? "bg-glitch-accent text-glitch-bg ring-glitch-accent"
                      : "text-glitch-muted ring-glitch-border hover:text-glitch-text",
                  )}
                >
                  {t(`designer.anchor.${a}`)}
                </button>
              ))}
            </div>
            {(
              [
                ["x", 0],
                ["y", 1],
              ] as const
            ).map(([axis, i]) => (
              <label key={axis} className="flex items-center gap-3 text-xs text-glitch-muted">
                <span className="w-16">{t(`designer.effect.offset${axis.toUpperCase()}`)}</span>
                <input
                  type="range"
                  min={-0.5}
                  max={0.5}
                  step={0.01}
                  value={offset[i]}
                  onChange={(e) => {
                    const next: [number, number] = [...offset];
                    next[i] = Number(e.target.value);
                    setRender({ offset: next });
                  }}
                  className="flex-1 accent-(--glitch-accent)"
                />
                <span className="w-10 text-right tabular-nums">{Math.round(offset[i] * 100)}%</span>
              </label>
            ))}
            <label className="flex items-center gap-3 text-xs text-glitch-muted">
              <span className="w-16">{t("designer.effect.scale")}</span>
              <input type="range" min={0.25} max={4} step={0.05} value={draft.render.scale ?? 1} onChange={(e) => setRender({ scale: Number(e.target.value) })} className="flex-1 accent-(--glitch-accent)" />
              <span className="w-10 text-right tabular-nums">{(draft.render.scale ?? 1).toFixed(2)}×</span>
            </label>
            <label className="flex items-center gap-3 text-xs text-glitch-muted">
              <span className="w-16">{t("designer.effect.opacity")}</span>
              <input type="range" min={0.1} max={1} step={0.05} value={draft.render.opacity ?? 1} onChange={(e) => setRender({ opacity: Number(e.target.value) })} className="flex-1 accent-(--glitch-accent)" />
              <span className="w-10 text-right tabular-nums">{Math.round((draft.render.opacity ?? 1) * 100)}%</span>
            </label>
          </fieldset>

          {draft.slot === "community.entrance" ? (
            <div role="radiogroup" aria-label={t("designer.effect.reveal")} className="space-y-1.5 rounded-xl bg-glitch-bg/40 p-3 ring-1 ring-glitch-border">
              <p className="text-xs font-semibold text-glitch-text">{t("designer.effect.reveal")}</p>
              <p className="text-[11px] text-glitch-muted">{t("designer.effect.revealHint")}</p>
              <div className="flex flex-wrap gap-1">
                {(["together", "effect_first", "avatar_first"] as const).map((v) => (
                  <button
                    key={v}
                    type="button"
                    role="radio"
                    aria-checked={(draft.render.reveal ?? "together") === v}
                    onClick={() => setRender({ reveal: v === "together" ? undefined : v })}
                    className={cn(
                      "rounded-md px-2.5 py-1 text-xs ring-1",
                      (draft.render.reveal ?? "together") === v ? "bg-glitch-accent text-glitch-bg ring-glitch-accent" : "text-glitch-muted ring-glitch-border hover:text-glitch-text",
                    )}
                  >
                    {t(`designer.effect.reveal_${v}`)}
                  </button>
                ))}
              </div>
            </div>
          ) : null}
          {draft.slot === "community.entrance" ? (
            <fieldset className="space-y-2 rounded-xl bg-glitch-bg/40 p-3 ring-1 ring-amber-400/30">
              <legend className="px-1 text-xs font-semibold text-amber-200">{t("designer.effect.premium")}</legend>
              <p className="text-[11px] text-glitch-muted">{t("designer.effect.premiumHint")}</p>
              <div role="radiogroup" aria-label={t("designer.effect.shake")} className="flex flex-wrap items-center gap-1">
                <span className="mr-1 w-16 text-xs text-glitch-muted">{t("designer.effect.shake")}</span>
                {(["", "soft", "strong"] as const).map((v) => (
                  <button
                    key={v || "none"}
                    type="button"
                    role="radio"
                    disabled={!legendary}
                    aria-checked={(draft.render.shake ?? "") === v}
                    onClick={() => setRender({ shake: v || undefined })}
                    className={cn(
                      "rounded-md px-2.5 py-1 text-xs ring-1 disabled:opacity-40",
                      (draft.render.shake ?? "") === v ? "bg-amber-400 text-glitch-bg ring-amber-400" : "text-glitch-muted ring-glitch-border hover:text-glitch-text",
                    )}
                  >
                    {t(`designer.effect.shake_${v || "none"}`)}
                  </button>
                ))}
              </div>
              <label className="flex items-center gap-2 text-xs text-glitch-text">
                <input
                  type="checkbox"
                  disabled={!legendary}
                  checked={Boolean(draft.render.cinematic)}
                  onChange={(e) => setRender({ cinematic: e.target.checked || undefined })}
                  className="size-4 accent-amber-400"
                />
                {t("designer.effect.cinematic")}
              </label>
              <button
                type="button"
                disabled={!draft.render.asset}
                onClick={() =>
                  previewTrigger({
                    kind: "entrance",
                    user_id: me.id,
                    community_id: "preview",
                    render: legendary ? draft.render : { ...draft.render, shake: undefined, cinematic: undefined },
                    preview_name: me.name,
                    preview_seed: me.seed,
                  })
                }
                className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}
              >
                <Play className="size-3.5" aria-hidden /> {t("designer.effect.playIntro")}
              </button>
            </fieldset>
          ) : null}

          <fieldset className="space-y-2">
            <legend className="text-xs font-semibold text-glitch-muted">{t("designer.effect.colors")}</legend>
            <div className="flex items-center gap-2">
              {[0, 1].map((i) => (
                <input
                  key={i}
                  type="color"
                  aria-label={t("designer.effect.color", { n: i + 1 })}
                  value={colors[i] ?? (i === 0 ? "#818cf8" : "#22d3ee")}
                  onChange={(e) => {
                    const next = [...colors];
                    next[i] = e.target.value.toLowerCase();
                    if (i === 1 && !next[0]) next[0] = "#818cf8";
                    setRender({ colors: next });
                  }}
                  className="h-9 w-14 cursor-pointer rounded-md border border-glitch-border bg-transparent"
                />
              ))}
              {colors.length ? (
                <button type="button" onClick={() => setRender({ colors: undefined })} className="text-xs text-glitch-muted hover:text-glitch-text">
                  {t("designer.effect.noColors")}
                </button>
              ) : null}
            </div>
          </fieldset>

          <button type="button" disabled={!ready || save.isPending} onClick={submit} className={cn(buttonVariants(), "w-full gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}>
            {save.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Save className="size-4" aria-hidden />}
            {draft.slug ? t("designer.save") : t("designer.effect.create")}
          </button>
        </div>
      </section>

      <AssetPicker
        open={picker}
        onOpenChange={setPicker}
        value={draft.render.asset}
        onPick={(key) => {
          setRender({ asset: key });
          setPicker(false);
        }}
      />
    </div>
  );
}
