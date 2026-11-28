"use client";

import { useMemo, useState } from "react";
import { Archive, Loader2, Plus, Rocket, Save } from "lucide-react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, Nameplate, ProfileDecor } from "@/components/cosmetics/decorations";
import type { Me } from "@/components/cosmetics/item-preview";
import { themeStyle, useBilingual } from "@/components/cosmetics/shop-view";
import { errorMessage } from "@/components/designer/effects-tab";
import { Field, Select, StatusPill } from "@/components/designer/shared";
import { buttonVariants } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { useCatalog } from "@/hooks/cosmetics/use-cosmetics";
import {
  usePublish,
  useRetire,
  useSaveCollection,
  useSavePack,
  type CollectionDraft,
  type DesignerCollection,
  type DesignerPack,
  type PackDraft,
  type Workspace,
} from "@/hooks/cosmetics/use-designer";
import { useFormat, useT } from "@/i18n/provider";
import { slugify } from "@/lib/cosmetics/import-parse";
import { SLOT_ORDER, type Equipped, type Loadout, type Price, type SlotKey } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

const DIGITS: Record<Price["currency"], number> = { USD: 2, VND: 0 };

function emptyCollection(): CollectionDraft {
  return { theme: "", name: { en: "", vi: "" }, description: { en: "", vi: "" }, colors: ["#818cf8", "#22d3ee"], expected_version: 0 };
}

function emptyPack(collection: string): PackDraft {
  return { collection, name: { en: "", vi: "" }, description: { en: "", vi: "" }, slots: {}, price: null, expected_version: 0 };
}

/** Every item a pack may use: designer items (any state but retired) and the published catalog. */
function useSlotOptions(ws: Workspace) {
  const catalog = useCatalog();
  return useMemo(() => {
    const byKey = new Map<string, Equipped & { label: { en: string; vi: string }; status: string; designer: boolean; slots: SlotKey[] }>();
    for (const it of ws.items) {
      if (it.status === "RETIRED" || it.status === "REVOKED") continue;
      byKey.set(it.slug, { item: it.slug, kind: it.kind, revision: it.revision, render: it.render, label: it.name, status: it.status, designer: true, slots: it.slots });
    }
    for (const it of catalog.data?.items ?? []) {
      if (byKey.has(it.slug) || it.status !== "PUBLISHED") continue;
      byKey.set(it.slug, { item: it.slug, kind: it.kind, revision: it.revision, render: it.render, label: it.name, status: it.status, designer: false, slots: it.slots });
    }
    return byKey;
  }, [ws.items, catalog.data]);
}

/** Whole-pack preview: profile card, avatar decorations and nameplate at once. */
function PackPreview({ look, me, colors }: { look: Loadout; me: Me; colors: string[] }) {
  return (
    <div className="space-y-3 rounded-2xl p-4 ring-1 ring-glitch-border" style={themeStyle(colors)}>
      <ProfileDecor loadout={look}>
        <div className="h-16 bg-linear-to-br from-glitch-accent/30 via-glitch-surface-2 to-glitch-surface" />
        <div className="-mt-9 px-5 pb-5">
          <DecoratedAvatar loadout={look} size={80}>
            <UserAvatar name={me.name} dicebearSeed={me.seed} size="xl" className="rounded-full ring-4 ring-glitch-surface" />
          </DecoratedAvatar>
          <Nameplate loadout={look} className="-mx-2 mt-3 px-2 py-1">
            <p className="font-display text-lg font-semibold text-glitch-text">{me.name}</p>
          </Nameplate>
        </div>
      </ProfileDecor>
    </div>
  );
}

function PackEditor({ ws, me, collection, pack, onSaved }: { ws: Workspace; me: Me; collection: DesignerCollection; pack?: DesignerPack; onSaved: (slug: string) => void }) {
  const t = useT();
  const name = useBilingual();
  const fmt = useFormat();
  const save = useSavePack();
  const options = useSlotOptions(ws);
  const [draft, setDraft] = useState<PackDraft>(() =>
    pack
      ? { slug: pack.slug, collection: collection.slug, name: pack.name, description: pack.description, slots: pack.slots, price: pack.price, expected_version: pack.version }
      : emptyPack(collection.slug),
  );
  const [currency, setCurrency] = useState<Price["currency"]>(pack?.price?.currency ?? "USD");
  const [amount, setAmount] = useState(() => (pack?.price ? String(pack.price.amount_minor / 10 ** DIGITS[pack.price.currency]) : ""));
  const free = !amount.trim() || Number(amount) === 0;
  const parsed = Number(amount.replace(",", "."));
  const priceOk = free || (Number.isFinite(parsed) && parsed > 0 && parsed <= 1_000_000);
  const price: Price | null = free || !priceOk ? null : { amount_minor: Math.round(parsed * 10 ** DIGITS[currency]), currency };
  const look: Loadout = {
    user_id: "preview",
    version: 0,
    slots: Object.fromEntries(
      Object.entries(draft.slots)
        .map(([slot, slug]) => [slot, slug ? options.get(slug) : undefined])
        .filter(([, v]) => v),
    ),
  };
  const filled = Object.values(draft.slots).filter(Boolean).length;
  const locked = pack?.status === "RETIRED";

  const submit = () =>
    save.mutate(
      { ...draft, slots: Object.fromEntries(Object.entries(draft.slots).filter(([, v]) => v)), price },
      {
        onSuccess: (p) => {
          setDraft((d) => ({ ...d, slug: p.slug, expected_version: p.version }));
          toast.success(t("designer.pack.saved"));
          onSaved(p.slug);
        },
        onError: (e) => toast.error(errorMessage(t, e)),
      },
    );

  return (
    <div className="grid gap-5 lg:grid-cols-[minmax(0,1fr)_340px]">
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2">
          <Field label={t("designer.nameEn")} htmlFor="pk-en">
            <Input id="pk-en" value={draft.name.en} maxLength={80} onChange={(e) => setDraft({ ...draft, name: { ...draft.name, en: e.target.value } })} />
          </Field>
          <Field label={t("designer.nameVi")} htmlFor="pk-vi">
            <Input id="pk-vi" value={draft.name.vi} maxLength={80} onChange={(e) => setDraft({ ...draft, name: { ...draft.name, vi: e.target.value } })} />
          </Field>
          <Field label={t("designer.descEn")} htmlFor="pk-den">
            <Input id="pk-den" value={draft.description.en} maxLength={280} onChange={(e) => setDraft({ ...draft, description: { ...draft.description, en: e.target.value } })} />
          </Field>
          <Field label={t("designer.descVi")} htmlFor="pk-dvi">
            <Input id="pk-dvi" value={draft.description.vi} maxLength={280} onChange={(e) => setDraft({ ...draft, description: { ...draft.description, vi: e.target.value } })} />
          </Field>
        </div>
        <fieldset className="space-y-2">
          <legend className="text-xs font-semibold text-glitch-muted">{t("designer.pack.slots", { n: filled })}</legend>
          <div className="grid gap-2 sm:grid-cols-2">
            {SLOT_ORDER.map((slot) => {
              const choices = [...options.values()].filter((o) => o.slots.includes(slot));
              return (
                <Field key={slot} label={t(`cosmetics.slot.${slot}`)} htmlFor={`pk-${slot}`}>
                  <Select
                    id={`pk-${slot}`}
                    value={draft.slots[slot] ?? ""}
                    onChange={(e) => setDraft({ ...draft, slots: { ...draft.slots, [slot]: e.target.value || undefined } })}
                  >
                    <option value="">{t("designer.pack.empty")}</option>
                    {choices.map((o) => (
                      <option key={o.item} value={o.item}>
                        {name(o.label)}
                        {o.designer ? (o.status === "DRAFT" ? ` · ${t("designer.status.DRAFT")}` : "") : ` · ${t("designer.pack.catalog")}`}
                      </option>
                    ))}
                  </Select>
                </Field>
              );
            })}
          </div>
        </fieldset>
        <fieldset className="grid gap-3 sm:grid-cols-[1fr_120px]">
          <legend className="mb-1 text-xs font-semibold text-glitch-muted">{t("designer.pack.price")}</legend>
          <Field label={t("designer.pack.amount")} htmlFor="pk-amount" hint={price ? t("designer.pack.listed", { price: fmt.money(price.amount_minor, price.currency) }) : t("designer.pack.freeHint")}>
            <Input id="pk-amount" inputMode="decimal" value={amount} placeholder="0" onChange={(e) => setAmount(e.target.value)} aria-invalid={!priceOk} />
          </Field>
          <Field label={t("designer.pack.currency")} htmlFor="pk-cur">
            <Select id="pk-cur" value={currency} onChange={(e) => setCurrency(e.target.value as Price["currency"])}>
              <option value="USD">USD</option>
              <option value="VND">VND</option>
            </Select>
          </Field>
        </fieldset>
        {!draft.slots["community.entrance"] ? <p className="text-xs text-amber-200">{t("designer.pack.needsEntrance")}</p> : null}
        <p className="text-xs text-glitch-muted">{t("designer.pack.saleNote")}</p>
        <button
          type="button"
          disabled={locked || save.isPending || filled < 2 || !draft.slots["community.entrance"] || !priceOk || !draft.name.en.trim() || !draft.name.vi.trim()}
          onClick={submit}
          className={cn(buttonVariants(), "gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}
        >
          {save.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Save className="size-4" aria-hidden />}
          {draft.slug ? t("designer.save") : t("designer.pack.create")}
        </button>
      </div>
      <div className="space-y-2">
        <p className="text-xs font-semibold tracking-wide text-glitch-muted uppercase">{t("designer.pack.preview")}</p>
        <PackPreview look={look} me={me} colors={collection.colors} />
      </div>
    </div>
  );
}

function CollectionForm({ initial, onSaved }: { initial?: DesignerCollection; onSaved: (slug: string) => void }) {
  const t = useT();
  const save = useSaveCollection();
  const [d, setD] = useState<CollectionDraft>(() =>
    initial
      ? { slug: initial.slug, theme: initial.theme, name: initial.name, description: initial.description, colors: initial.colors, expected_version: initial.version }
      : emptyCollection(),
  );
  const submit = () =>
    save.mutate(
      { ...d, theme: d.theme || slugify(d.name.en) },
      {
        onSuccess: (c) => {
          setD((x) => ({ ...x, slug: c.slug, theme: c.theme, expected_version: c.version }));
          toast.success(t("designer.collection.saved"));
          onSaved(c.slug);
        },
        onError: (e) => toast.error(errorMessage(t, e)),
      },
    );
  return (
    <div className="space-y-3">
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label={t("designer.nameEn")} htmlFor="col-en">
          <Input id="col-en" value={d.name.en} maxLength={80} onChange={(e) => setD({ ...d, name: { ...d.name, en: e.target.value } })} />
        </Field>
        <Field label={t("designer.nameVi")} htmlFor="col-vi">
          <Input id="col-vi" value={d.name.vi} maxLength={80} onChange={(e) => setD({ ...d, name: { ...d.name, vi: e.target.value } })} />
        </Field>
        <Field label={t("designer.descEn")} htmlFor="col-den">
          <Input id="col-den" value={d.description.en} maxLength={280} onChange={(e) => setD({ ...d, description: { ...d.description, en: e.target.value } })} />
        </Field>
        <Field label={t("designer.descVi")} htmlFor="col-dvi">
          <Input id="col-dvi" value={d.description.vi} maxLength={280} onChange={(e) => setD({ ...d, description: { ...d.description, vi: e.target.value } })} />
        </Field>
      </div>
      <div className="flex flex-wrap items-end gap-3">
        <Field label={t("designer.collection.colors")}>
          <div className="flex gap-2">
            {[0, 1].map((i) => (
              <input
                key={i}
                type="color"
                aria-label={t("designer.effect.color", { n: i + 1 })}
                value={d.colors[i] ?? "#22d3ee"}
                onChange={(e) => {
                  const next = [...d.colors];
                  next[i] = e.target.value.toLowerCase();
                  setD({ ...d, colors: next });
                }}
                className="h-9 w-14 cursor-pointer rounded-md border border-glitch-border bg-transparent"
              />
            ))}
          </div>
        </Field>
        <button
          type="button"
          disabled={save.isPending || !d.name.en.trim() || !d.name.vi.trim()}
          onClick={submit}
          className={cn(buttonVariants(), "gap-1.5")}
        >
          {save.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Save className="size-4" aria-hidden />}
          {d.slug ? t("designer.save") : t("designer.collection.create")}
        </button>
      </div>
    </div>
  );
}

/** Collections (themes) hold packs; a pack bundles effects for many slots and carries the list price. */
export function CollectionsTab({ ws, me }: { ws: Workspace; me: Me }) {
  const t = useT();
  const name = useBilingual();
  const fmt = useFormat();
  const publish = usePublish();
  const retire = useRetire();
  const [selected, setSelected] = useState<string | "new" | null>(ws.collections[0]?.slug ?? "new");
  const [pack, setPack] = useState<string | "new" | null>(null);
  const [confirm, setConfirm] = useState<"publish" | "retire" | null>(null);
  const col = ws.collections.find((c) => c.slug === selected);
  const packs = ws.sets.filter((s) => s.collection === col?.slug);
  const openPack = pack === "new" ? undefined : packs.find((p) => p.slug === pack);

  const act = () => {
    if (!col || !confirm) return;
    const m = confirm === "publish" ? publish : retire;
    m.mutate(
      { slug: col.slug, expected_version: col.version },
      {
        onSuccess: () => {
          toast.success(confirm === "publish" ? t("designer.collection.published") : t("designer.collection.retired"));
          setConfirm(null);
        },
        onError: (e) => {
          toast.error(errorMessage(t, e));
          setConfirm(null);
        },
      },
    );
  };

  return (
    <div className="grid gap-6 xl:grid-cols-[280px_minmax(0,1fr)]">
      <aside className="space-y-2" aria-label={t("designer.collection.list")}>
        <button type="button" onClick={() => setSelected("new")} className={cn(buttonVariants({ size: "sm" }), "w-full gap-1")}>
          <Plus className="size-4" aria-hidden /> {t("designer.collection.new")}
        </button>
        <ul className="space-y-1.5">
          {ws.collections.map((c) => (
            <li key={c.slug}>
              <button
                type="button"
                onClick={() => {
                  setSelected(c.slug);
                  setPack(null);
                }}
                aria-pressed={selected === c.slug}
                className={cn(
                  "w-full overflow-hidden rounded-xl text-left ring-1 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none",
                  selected === c.slug ? "ring-2 ring-glitch-accent" : "ring-glitch-border hover:ring-glitch-accent/40",
                )}
              >
                <span className="block h-10" style={themeStyle(c.colors)} />
                <span className="flex items-center justify-between gap-2 bg-glitch-surface px-3 py-2">
                  <span className="truncate text-sm font-semibold text-glitch-text">{name(c.name)}</span>
                  <StatusPill status={c.status} />
                </span>
              </button>
            </li>
          ))}
        </ul>
      </aside>

      <section className="min-w-0 space-y-6">
        {selected === "new" || !col ? (
          <div className="rounded-2xl bg-glitch-surface p-5 ring-1 ring-glitch-border">
            <h3 className="mb-1 font-display text-lg font-semibold text-glitch-text">{t("designer.collection.new")}</h3>
            <p className="mb-4 text-sm text-glitch-muted">{t("designer.collection.newBody")}</p>
            <CollectionForm key="new" onSaved={(slug) => setSelected(slug)} />
          </div>
        ) : (
          <>
            <div className="overflow-hidden rounded-2xl ring-1 ring-glitch-border">
              <div className="flex flex-wrap items-end justify-between gap-3 p-5" style={themeStyle(col.colors)}>
                <div>
                  <StatusPill status={col.status} />
                  <h3 className="mt-2 font-display text-2xl font-semibold text-glitch-text">{name(col.name)}</h3>
                  <p className="text-sm text-glitch-muted">{name(col.description)}</p>
                </div>
                <div className="flex gap-2">
                  {col.status !== "RETIRED" ? (
                    <button type="button" onClick={() => setConfirm("publish")} disabled={packs.length === 0} className={cn(buttonVariants(), "gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}>
                      <Rocket className="size-4" aria-hidden /> {col.status === "PUBLISHED" ? t("designer.collection.republish") : t("designer.collection.publish")}
                    </button>
                  ) : null}
                  {col.status === "PUBLISHED" ? (
                    <button type="button" onClick={() => setConfirm("retire")} className={cn(buttonVariants({ variant: "outline" }), "gap-1.5")}>
                      <Archive className="size-4" aria-hidden /> {t("designer.collection.retire")}
                    </button>
                  ) : null}
                </div>
              </div>
              <div className="bg-glitch-surface p-5">
                <CollectionForm key={col.slug + col.version} initial={col} onSaved={() => undefined} />
              </div>
            </div>

            <div className="space-y-3">
              <div className="flex items-center justify-between gap-2">
                <h3 className="font-display text-lg font-semibold text-glitch-text">{t("designer.pack.title")}</h3>
                {col.status !== "RETIRED" ? (
                  <button type="button" onClick={() => setPack("new")} className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1")}>
                    <Plus className="size-4" aria-hidden /> {t("designer.pack.new")}
                  </button>
                ) : null}
              </div>
              {packs.length === 0 && pack !== "new" ? <p className="text-sm text-glitch-muted">{t("designer.pack.none")}</p> : null}
              <ul className="flex flex-wrap gap-2">
                {packs.map((p) => (
                  <li key={p.slug}>
                    <button
                      type="button"
                      onClick={() => setPack(p.slug)}
                      aria-pressed={pack === p.slug}
                      className={cn(
                        "flex items-center gap-2 rounded-full px-3 py-1.5 text-sm ring-1",
                        pack === p.slug ? "bg-glitch-accent/10 ring-glitch-accent" : "bg-glitch-surface ring-glitch-border hover:ring-glitch-accent/40",
                      )}
                    >
                      <span className="font-medium text-glitch-text">{name(p.name)}</span>
                      <span className="text-xs text-glitch-muted">
                        {p.price && p.price.amount_minor > 0 ? fmt.money(p.price.amount_minor, p.price.currency) : t("designer.pack.free")}
                      </span>
                      <StatusPill status={p.status} />
                    </button>
                  </li>
                ))}
              </ul>
              {pack ? (
                <div className="rounded-2xl bg-glitch-surface p-5 ring-1 ring-glitch-border">
                  <PackEditor key={pack} ws={ws} me={me} collection={col} pack={openPack} onSaved={(slug) => setPack(slug)} />
                </div>
              ) : null}
            </div>
          </>
        )}
      </section>

      <Dialog open={confirm !== null} onOpenChange={(o) => !o && setConfirm(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{confirm === "publish" ? t("designer.collection.publishTitle") : t("designer.collection.retireTitle")}</DialogTitle>
            <DialogDescription>
              {confirm === "publish" ? t("designer.collection.publishBody", { n: packs.length }) : t("designer.collection.retireBody")}
            </DialogDescription>
          </DialogHeader>
          {confirm === "publish" ? (
            <ul className="space-y-1 text-sm">
              {packs.map((p) => (
                <li key={p.slug} className="flex justify-between gap-3 text-glitch-text">
                  <span>{name(p.name)}</span>
                  <span className="text-glitch-muted">{p.price && p.price.amount_minor > 0 ? fmt.money(p.price.amount_minor, p.price.currency) : t("designer.pack.free")}</span>
                </li>
              ))}
            </ul>
          ) : null}
          <DialogFooter>
            <button type="button" onClick={() => setConfirm(null)} className={cn(buttonVariants({ variant: "outline" }))}>
              {t("designer.cancel")}
            </button>
            <button type="button" disabled={publish.isPending || retire.isPending} onClick={act} className={cn(buttonVariants(), "gap-1.5")}>
              {publish.isPending || retire.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : null}
              {confirm === "publish" ? t("designer.collection.publish") : t("designer.collection.retire")}
            </button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
