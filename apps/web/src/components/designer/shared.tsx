"use client";

import { useMemo, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode, type RefObject } from "react";
import { Search } from "lucide-react";

import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, Nameplate, ProfileDecor } from "@/components/cosmetics/decorations";
import type { Me } from "@/components/cosmetics/item-preview";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { useCatalog } from "@/hooks/cosmetics/use-cosmetics";
import { useLibrary } from "@/hooks/cosmetics/use-designer";
import { useT } from "@/i18n/provider";
import { anchorTranslate, pivotTranslate, pixelScale, placement, rotateCss, type Anchor } from "@/lib/cosmetics/sprite-math";
import type { Loadout, RenderSpec, SlotKey } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

/** Native select styled like the design-system inputs (keyboard and screen-reader native). */
export function Select({ className, ...props }: React.ComponentProps<"select">) {
  return (
    <select
      className={cn(
        "h-9 w-full rounded-lg border border-glitch-border bg-glitch-surface px-2.5 text-sm text-glitch-text outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
        className,
      )}
      {...props}
    />
  );
}

export function Field({ label, hint, children, htmlFor }: { label: string; hint?: string; children: ReactNode; htmlFor?: string }) {
  return (
    <div className="space-y-1.5">
      <label htmlFor={htmlFor} className="block text-xs font-semibold text-glitch-muted">
        {label}
      </label>
      {children}
      {hint ? <p className="text-[11px] text-glitch-muted/80">{hint}</p> : null}
    </div>
  );
}

export function StatusPill({ status }: { status: string }) {
  const t = useT();
  const tone: Record<string, string> = {
    DRAFT: "bg-amber-500/15 text-amber-300",
    PUBLISHED: "bg-glitch-success/15 text-glitch-success",
    RETIRED: "bg-glitch-surface-2 text-glitch-muted",
    REVOKED: "bg-glitch-danger/15 text-glitch-danger",
  };
  return (
    <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-semibold tracking-wide uppercase", tone[status] ?? tone.RETIRED)}>
      {t(`designer.status.${status}`)}
    </span>
  );
}

/** A sprite tile: still frame, plays while hovered or selected. */
export function AssetTile({ assetKey, label, sub, selected, onPick }: { assetKey: string; label: string; sub?: string; selected?: boolean; onPick?: () => void }) {
  const sheet = useSheet(assetKey);
  const [hover, setHover] = useState(false);
  const body = (
    <>
      <span className="relative grid h-24 place-items-center overflow-hidden rounded-lg bg-[repeating-conic-gradient(var(--glitch-surface-2)_0%_25%,transparent_0%_50%)] bg-[length:16px_16px]">
        {sheet ? <Sprite asset={assetKey} mode={hover || selected ? "loop" : "static"} scale={pixelScale(sheet, 80)} /> : null}
      </span>
      <span className="mt-1.5 block truncate text-xs font-medium text-glitch-text">{label}</span>
      {sub ? <span className="block truncate text-[10px] text-glitch-muted">{sub}</span> : null}
    </>
  );
  const cls = cn(
    "block w-full rounded-xl p-2 text-left ring-1 transition",
    selected ? "bg-glitch-accent/10 ring-2 ring-glitch-accent" : "bg-glitch-surface ring-glitch-border hover:ring-glitch-accent/50",
  );
  return onPick ? (
    <button
      type="button"
      onClick={onPick}
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
      onFocus={() => setHover(true)}
      onBlur={() => setHover(false)}
      aria-pressed={selected}
      className={cn(cls, "focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none")}
    >
      {body}
    </button>
  ) : (
    <div className={cls} onMouseEnter={() => setHover(true)} onMouseLeave={() => setHover(false)}>
      {body}
    </div>
  );
}

/** Every bundled PVFX sheet the launch catalog already uses (the "GLITCH" source). */
export function useBundledAssets(): string[] {
  const catalog = useCatalog();
  return useMemo(() => {
    const keys = new Set<string>();
    for (const it of catalog.data?.items ?? []) if (it.render.asset.startsWith("pvfx/")) keys.add(it.render.asset);
    return [...keys].sort();
  }, [catalog.data]);
}

export function prettyKey(key: string): string {
  const [, family = "", effect = ""] = key.split("/");
  const [name, variant] = effect.split("@");
  return `${name!.replace(/-/g, " ")}${variant ? ` (${variant})` : ""} · ${family}`;
}

/** Choose an asset: Designer uploads (searchable, paged) or bundled GLITCH sheets. */
export function AssetPicker({ open, onOpenChange, value, onPick }: { open: boolean; onOpenChange: (o: boolean) => void; value?: string; onPick: (key: string) => void }) {
  const t = useT();
  const [source, setSource] = useState<"uploads" | "bundled">("uploads");
  const [q, setQ] = useState("");
  const lib = useLibrary(q.trim(), "", open && source === "uploads");
  const bundled = useBundledAssets();
  const uploads = lib.data?.pages.flatMap((p) => p.items) ?? [];
  const shownBundled = bundled.filter((k) => !q.trim() || k.includes(q.trim().toLowerCase()));
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[85vh] max-w-3xl overflow-hidden sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{t("designer.picker.title")}</DialogTitle>
          <DialogDescription>{t("designer.picker.body")}</DialogDescription>
        </DialogHeader>
        <div className="flex flex-wrap items-center gap-2">
          <div role="radiogroup" aria-label={t("designer.picker.source")} className="flex gap-1 rounded-lg bg-glitch-surface p-1 ring-1 ring-glitch-border">
            {(["uploads", "bundled"] as const).map((s) => (
              <button
                key={s}
                type="button"
                role="radio"
                aria-checked={source === s}
                onClick={() => setSource(s)}
                className={cn("rounded-md px-3 py-1 text-xs font-medium", source === s ? "bg-glitch-accent text-glitch-bg" : "text-glitch-muted hover:text-glitch-text")}
              >
                {t(`designer.picker.${s}`)}
              </button>
            ))}
          </div>
          <div className="relative min-w-48 flex-1">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-glitch-muted" aria-hidden />
            <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("designer.library.search")} className="pl-8" aria-label={t("designer.library.search")} />
          </div>
        </div>
        <div className="-mx-1 max-h-[55vh] overflow-y-auto px-1 pb-1">
          {source === "uploads" ? (
            uploads.length === 0 ? (
              <p className="py-10 text-center text-sm text-glitch-muted">{lib.isLoading ? t("designer.loading") : t("designer.picker.noUploads")}</p>
            ) : (
              <ul className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {uploads.map((a) => (
                  <li key={a.id}>
                    <AssetTile assetKey={a.key} label={a.name} sub={`${a.family} · ${a.frame_count}f`} selected={value === a.key} onPick={() => onPick(a.key)} />
                  </li>
                ))}
              </ul>
            )
          ) : (
            <ul className="grid grid-cols-2 gap-2 sm:grid-cols-4">
              {shownBundled.map((k) => (
                <li key={k}>
                  <AssetTile assetKey={k} label={prettyKey(k)} selected={value === k} onPick={() => onPick(k)} />
                </li>
              ))}
            </ul>
          )}
          {source === "uploads" && lib.hasNextPage ? (
            <div className="mt-3 text-center">
              <button type="button" onClick={() => void lib.fetchNextPage()} className="text-sm font-medium text-glitch-accent hover:underline">
                {t("designer.library.more")}
              </button>
            </div>
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  );
}

const KIND: Record<SlotKey, string> = {
  "avatar.frame": "AVATAR_DECORATION",
  "avatar.aura": "AVATAR_DECORATION",
  "nameplate.base": "NAMEPLATE",
  "profile.frame": "PROFILE_FRAME",
  "profile.effect": "PROFILE_EFFECT",
  "community.entrance": "COMMUNITY_ENTRANCE",
  "message.first": "FIRST_MESSAGE_EFFECT",
};

export function draftLoadout(slot: SlotKey, spec: RenderSpec, base?: Loadout["slots"]): Loadout {
  return { user_id: "draft", version: 0, slots: { ...(base ?? {}), [slot]: { item: "draft", kind: KIND[slot], revision: 1, render: spec } } };
}

/** Pointer drag that turns a position inside `host` into an anchor offset. */
export function useDragOffset(host: RefObject<HTMLElement | null>, anchor: Anchor | undefined, onChange: (o: [number, number]) => void) {
  const dragging = useRef(false);
  const update = (e: ReactPointerEvent) => {
    const el = host.current;
    if (!el) return;
    const r = el.getBoundingClientRect();
    const base = placement(anchor, [0, 0]);
    const round = (v: number) => Math.round(Math.max(-0.5, Math.min(0.5, v)) * 100) / 100;
    onChange([round((e.clientX - r.left) / r.width - base.left / 100), round((e.clientY - r.top) / r.height - base.top / 100)]);
  };
  return {
    onPointerDown: (e: ReactPointerEvent) => {
      dragging.current = true;
      (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
      update(e);
    },
    onPointerMove: (e: ReactPointerEvent) => {
      if (dragging.current) update(e);
    },
    onPointerUp: () => {
      dragging.current = false;
    },
  };
}

/**
 * Live surface for one slot with drag-to-place: the sprite follows the
 * pointer, the offset is saved with the item (render.anchor + render.offset).
 */
export function PlacementStage({
  slot,
  spec,
  me,
  colors,
  onOffset,
  replay = 0,
}: {
  slot: SlotKey;
  spec: RenderSpec;
  me: Me;
  colors?: string[];
  onOffset: (o: [number, number]) => void;
  replay?: number;
}) {
  const t = useT();
  const host = useRef<HTMLDivElement | null>(null);
  const defaultAnchor: Anchor = slot === "profile.effect" ? "bottom" : "center";
  const anchor = spec.anchor ?? defaultAnchor;
  const drag = useDragOffset(host, anchor, onOffset);
  const look = draftLoadout(slot, spec);
  const sheet = useSheet(spec.asset);
  const [a, b] = colors?.length ? colors : spec.colors?.length ? spec.colors : ["#818cf8", "#22d3ee"];
  const stageStyle = {
    background: `radial-gradient(120% 90% at 20% 0%, color-mix(in oklab, ${a} 30%, transparent), transparent 60%), radial-gradient(90% 80% at 100% 100%, color-mix(in oklab, ${b ?? a} 20%, transparent), transparent 60%), var(--glitch-surface)`,
  };
  const movable = slot !== "nameplate.base" && slot !== "profile.frame";
  const overlay = movable ? (
    <div
      {...drag}
      className="absolute inset-0 z-40 cursor-move touch-none"
      role="application"
      aria-label={t("designer.effect.dragHint")}
    />
  ) : null;

  let surface: ReactNode;
  if (slot === "avatar.frame" || slot === "avatar.aura") {
    surface = (
      <div className="grid h-72 place-items-center">
        <div ref={host} className="inline-flex">
          <DecoratedAvatar loadout={look} size={80} animate="always">
            <UserAvatar name={me.name} dicebearSeed={me.seed} size="xl" />
          </DecoratedAvatar>
        </div>
      </div>
    );
  } else if (slot === "nameplate.base") {
    surface = (
      <div className="grid h-72 place-items-center px-6">
        <Nameplate loadout={look} animate="always" className="flex w-full max-w-sm items-center gap-3 px-3 py-2.5">
          <UserAvatar name={me.name} dicebearSeed={me.seed} size="md" />
          <span className="text-base font-semibold text-glitch-text">{me.name}</span>
        </Nameplate>
      </div>
    );
  } else if (slot === "profile.frame" || slot === "profile.effect") {
    surface = (
      <div className="grid h-72 place-items-center p-6">
        <div ref={host} className="w-full max-w-md">
          <ProfileDecor key={replay} loadout={look} className="w-full">
            <div className="h-20 bg-linear-to-br from-glitch-accent/30 via-glitch-surface-2 to-glitch-surface" />
            <div className="-mt-8 h-32 px-5">
              <UserAvatar name={me.name} dicebearSeed={me.seed} size="lg" className="ring-4 ring-glitch-surface" />
              <p className="mt-1 font-semibold text-glitch-text">{me.name}</p>
            </div>
          </ProfileDecor>
        </div>
      </div>
    );
  } else {
    const at = placement(spec.anchor, spec.offset);
    surface = (
      <div ref={host} className="relative grid h-72 place-items-center">
        <UserAvatar name={me.name} dicebearSeed={me.seed} size="xl" />
        {sheet ? (
          <span
            className="pointer-events-none absolute z-20"
            style={{
              left: `${at.left}%`,
              top: `${at.top}%`,
              transform: (slot === "community.entrance" ? pivotTranslate(sheet, pixelScale(sheet, 190 * (spec.scale ?? 1))) : anchorTranslate(spec.anchor)) + rotateCss(spec.rotate),
            }}
            aria-hidden
          >
            <Sprite key={replay} asset={spec.asset} mode="loop" scale={pixelScale(sheet, 190 * (spec.scale ?? 1))} opacity={spec.opacity} />
          </span>
        ) : null}
      </div>
    );
  }
  return (
    <div className="relative overflow-hidden rounded-2xl ring-1 ring-glitch-border" style={stageStyle}>
      {surface}
      {overlay}
      <p className="pointer-events-none absolute bottom-2 left-3 z-50 text-[11px] text-glitch-muted">
        {movable ? t("designer.effect.dragHint") : t("designer.effect.fixedHint")}
      </p>
    </div>
  );
}
