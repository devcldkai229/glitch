"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import { useReducedMotion } from "motion/react";
import { Clock, Search, Star, X } from "lucide-react";

import { useLocale, useT } from "@/i18n/provider";
import {
  stickerSrc,
  useStickerFavorites,
  useStickerPack,
  useStickerPacks,
  useStickerRecents,
  useStickerSearch,
  useToggleFavorite,
  type StickerItemWire,
  type StickerPackWire,
} from "@/lib/stickers/stickers";
import { cn } from "@/lib/utils";

type Tab = "EMOJI" | "STICKER";
type Section = { kind: "favorites" } | { kind: "recents" } | { kind: "pack"; pack: StickerPackWire };

/**
 * Sticker & animated emoji picker. Lazy by construction: the grid loads one
 * pack at a time in pages of 48 static thumbs; the animated file loads only
 * for the sticker under the pointer/focus. Clicking sends.
 */
export function StickerPicker({
  onPick,
  onClose,
}: {
  onPick: (sticker: StickerItemWire, pack?: StickerPackWire) => void;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const reduced = useReducedMotion();
  const [tab, setTab] = useState<Tab>("STICKER");
  const [query, setQuery] = useState("");
  const [debounced, setDebounced] = useState("");
  const [section, setSection] = useState<Section | null>(null);
  const [hovered, setHovered] = useState<StickerItemWire | null>(null);
  const searchRef = useRef<HTMLInputElement>(null);

  const packsQ = useStickerPacks(true);
  const favoritesQ = useStickerFavorites(true);
  const recentsQ = useStickerRecents(true);
  const toggleFav = useToggleFavorite();

  useEffect(() => {
    const id = window.setTimeout(() => setDebounced(query), 220);
    return () => window.clearTimeout(id);
  }, [query]);
  useEffect(() => searchRef.current?.focus(), []);

  const packs = useMemo(() => (packsQ.data?.items ?? []).filter((p) => p.kind === tab), [packsQ.data, tab]);
  const packById = useMemo(() => new Map((packsQ.data?.items ?? []).map((p) => [p.id, p])), [packsQ.data]);
  const favIds = useMemo(() => new Set((favoritesQ.data?.items ?? []).map((s) => s.id)), [favoritesQ.data]);
  const current: Section | null =
    section && (section.kind !== "pack" || section.pack.kind === tab)
      ? section
      : (favoritesQ.data?.items.length ?? 0) > 0
        ? { kind: "favorites" }
        : (recentsQ.data?.items.length ?? 0) > 0
          ? { kind: "recents" }
          : packs[0]
            ? { kind: "pack", pack: packs[0] }
            : null;

  const packQ = useStickerPack(current?.kind === "pack" ? current.pack.id : null);
  const searchQ = useStickerSearch(debounced);
  const searching = debounced.trim().length > 0;

  const items: StickerItemWire[] = searching
    ? (searchQ.data?.items ?? [])
    : current?.kind === "favorites"
      ? (favoritesQ.data?.items ?? [])
      : current?.kind === "recents"
        ? (recentsQ.data?.items ?? [])
        : (packQ.data?.pages.flatMap((p) => p.items) ?? []);
  const loading = searching ? searchQ.isLoading : current?.kind === "pack" ? packQ.isLoading : false;
  const packName = (p?: StickerPackWire) => (p ? (locale === "vi" ? p.name_vi : p.name) : "");
  const title = searching
    ? t("stickers.results", { q: debounced.trim() })
    : current?.kind === "favorites"
      ? t("stickers.favorites")
      : current?.kind === "recents"
        ? t("stickers.recents")
        : packName(current?.pack);
  const isEmojiGrid = !searching && current?.kind === "pack" && current.pack.kind === "EMOJI";

  // Load the next page when the sentinel scrolls into view.
  const sentinel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = sentinel.current;
    if (!el || searching || current?.kind !== "pack") return;
    const io = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting) && packQ.hasNextPage && !packQ.isFetchingNextPage) {
        void packQ.fetchNextPage();
      }
    });
    io.observe(el);
    return () => io.disconnect();
  }, [packQ, searching, current]);

  const grid = useRef<HTMLDivElement>(null);
  function onGridKey(e: React.KeyboardEvent) {
    const cols = isEmojiGrid ? 7 : 4;
    const delta = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: cols, ArrowUp: -cols }[e.key];
    if (!delta) return;
    const buttons = [...(grid.current?.querySelectorAll<HTMLButtonElement>("button[data-sticker]") ?? [])];
    const i = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const next = buttons[Math.max(0, Math.min(buttons.length - 1, (i < 0 ? 0 : i) + delta))];
    if (next) {
      e.preventDefault();
      next.focus();
    }
  }

  return (
    <div
      role="dialog"
      aria-label={t("stickers.title")}
      className="absolute right-0 bottom-full z-30 mb-2 flex h-[440px] w-[min(440px,calc(100vw-1.5rem))] flex-col overflow-hidden rounded-2xl border border-glitch-border/70 bg-glitch-surface shadow-2xl"
      onKeyDown={(e) => {
        if (e.key === "Escape") {
          e.stopPropagation();
          onClose();
        }
      }}
    >
      <div className="flex items-center gap-2 border-b border-glitch-border/60 p-2">
        <div role="tablist" className="flex rounded-lg bg-glitch-bg/60 p-0.5 text-xs font-semibold">
          {(["STICKER", "EMOJI"] as const).map((k) => (
            <button
              key={k}
              type="button"
              role="tab"
              aria-selected={tab === k}
              onClick={() => {
                setTab(k);
                setSection(null);
              }}
              className={cn(
                "rounded-md px-2.5 py-1 transition-colors",
                tab === k ? "bg-glitch-surface-2 text-glitch-text" : "text-glitch-muted hover:text-glitch-text",
              )}
            >
              {k === "STICKER" ? t("stickers.tabStickers") : t("stickers.tabEmoji")}
            </button>
          ))}
        </div>
        <label className="relative min-w-0 flex-1">
          <Search className="pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-glitch-muted" aria-hidden />
          <input
            ref={searchRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t("stickers.search")}
            aria-label={t("stickers.search")}
            className="h-8 w-full rounded-lg bg-glitch-bg/60 pr-2 pl-7 text-sm text-glitch-text ring-1 ring-glitch-border/60 outline-none placeholder:text-glitch-muted focus:ring-glitch-accent/60"
          />
        </label>
        <button
          type="button"
          onClick={onClose}
          aria-label={t("stickers.close")}
          className="grid size-8 place-items-center rounded-lg text-glitch-muted hover:bg-glitch-surface-2 hover:text-glitch-text"
        >
          <X className="size-4" />
        </button>
      </div>

      <div className="flex min-h-0 flex-1">
        <nav
          aria-label={t("stickers.packs")}
          className="flex w-12 shrink-0 flex-col items-center gap-1 overflow-y-auto border-r border-glitch-border/60 py-2 [scrollbar-width:none]"
        >
          <RailButton
            label={t("stickers.favorites")}
            active={!searching && current?.kind === "favorites"}
            onClick={() => {
              setQuery("");
              setSection({ kind: "favorites" });
            }}
          >
            <Star className="size-4" />
          </RailButton>
          <RailButton
            label={t("stickers.recents")}
            active={!searching && current?.kind === "recents"}
            onClick={() => {
              setQuery("");
              setSection({ kind: "recents" });
            }}
          >
            <Clock className="size-4" />
          </RailButton>
          <span className="my-1 h-px w-6 bg-glitch-border/70" aria-hidden />
          {packs.map((p) => (
            <RailButton
              key={p.id}
              label={packName(p)}
              active={!searching && current?.kind === "pack" && current.pack.id === p.id}
              onClick={() => {
                setQuery("");
                setSection({ kind: "pack", pack: p });
              }}
            >
              {p.tray_sticker_id ? (
                // eslint-disable-next-line @next/next/no-img-element -- same-origin, content-hash cached
                <img src={stickerSrc(p.tray_sticker_id, true)} alt="" loading="lazy" className="size-7 object-contain" />
              ) : (
                <span className="text-[10px]">{p.name.slice(0, 2)}</span>
              )}
            </RailButton>
          ))}
        </nav>

        <div className="flex min-w-0 flex-1 flex-col">
          <p className="px-3 pt-2 pb-1 text-[11px] font-semibold tracking-[0.06em] text-glitch-muted uppercase">{title}</p>
          <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-2" ref={grid} onKeyDown={onGridKey}>
            {loading ? (
              <div className={cn("grid gap-1", isEmojiGrid ? "grid-cols-7" : "grid-cols-4")}>
                {Array.from({ length: isEmojiGrid ? 28 : 12 }).map((_, i) => (
                  <span key={i} className="aspect-square animate-pulse rounded-lg bg-glitch-bg/60" />
                ))}
              </div>
            ) : items.length === 0 ? (
              <p className="px-2 py-10 text-center text-sm text-glitch-muted">
                {searching
                  ? t("stickers.noResults")
                  : current?.kind === "favorites"
                    ? t("stickers.noFavorites")
                    : current?.kind === "recents"
                      ? t("stickers.noRecents")
                      : t("stickers.empty")}
              </p>
            ) : (
              <div className={cn("grid gap-1", isEmojiGrid ? "grid-cols-7" : "grid-cols-4")}>
                {items.map((s) => (
                  <StickerCell
                    key={s.id}
                    sticker={s}
                    animate={!reduced && hovered?.id === s.id}
                    onHover={() => setHovered(s)}
                    onPick={() => onPick(s, packById.get(s.pack_id))}
                    label={locale === "vi" ? s.name_vi : s.name}
                  />
                ))}
              </div>
            )}
            <div ref={sentinel} className="h-4" aria-hidden />
            {packQ.isFetchingNextPage ? <p className="py-2 text-center text-xs text-glitch-muted">{t("stickers.loadingMore")}</p> : null}
          </div>
        </div>
      </div>

      <div className="flex h-12 items-center gap-2 border-t border-glitch-border/60 px-3">
        {hovered ? (
          <>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={stickerSrc(hovered.id, true)} alt="" className="size-8 object-contain" />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium text-glitch-text">{locale === "vi" ? hovered.name_vi : hovered.name}</p>
              <p className="truncate text-[11px] text-glitch-muted">{packName(packById.get(hovered.pack_id))}</p>
            </div>
            <button
              type="button"
              onClick={() => toggleFav.mutate({ sticker: hovered, on: !favIds.has(hovered.id) })}
              aria-pressed={favIds.has(hovered.id)}
              aria-label={favIds.has(hovered.id) ? t("stickers.unfavorite") : t("stickers.favorite")}
              className={cn(
                "grid size-8 place-items-center rounded-lg hover:bg-glitch-surface-2",
                favIds.has(hovered.id) ? "text-glitch-mention" : "text-glitch-muted",
              )}
            >
              <Star className={cn("size-4", favIds.has(hovered.id) && "fill-current")} />
            </button>
          </>
        ) : (
          <p className="flex-1 text-xs text-glitch-muted">{t("stickers.hint")}</p>
        )}
        <Link href="/app/legal/stickers" className="shrink-0 text-[11px] text-glitch-muted underline-offset-2 hover:underline">
          {t("stickers.credits")}
        </Link>
      </div>
    </div>
  );
}

function RailButton({
  label,
  active,
  onClick,
  children,
}: {
  label: string;
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      aria-pressed={active}
      onClick={onClick}
      className={cn(
        "grid size-9 shrink-0 place-items-center rounded-lg text-glitch-muted transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
        active ? "bg-glitch-surface-2 text-glitch-text" : "hover:bg-glitch-surface-2/70 hover:text-glitch-text",
      )}
    >
      {children}
    </button>
  );
}

function StickerCell({
  sticker,
  animate,
  onHover,
  onPick,
  label,
}: {
  sticker: StickerItemWire;
  animate: boolean;
  onHover: () => void;
  onPick: () => void;
  label: string;
}) {
  const [failed, setFailed] = useState(false);
  return (
    <button
      type="button"
      data-sticker
      title={label}
      aria-label={label}
      onMouseEnter={onHover}
      onFocus={onHover}
      onClick={onPick}
      className="group/cell grid aspect-square place-items-center rounded-lg p-1 transition-colors outline-none hover:bg-glitch-surface-2 focus-visible:bg-glitch-surface-2 focus-visible:ring-2 focus-visible:ring-glitch-accent"
    >
      {failed ? (
        // File missing in storage: show the emoji / name, never a broken-image icon.
        <span className="line-clamp-2 px-1 text-center text-[11px] leading-tight text-glitch-muted">
          {sticker.emoji || label}
        </span>
      ) : (
        /* eslint-disable-next-line @next/next/no-img-element -- same-origin, content-hash cached */
        <img
          src={stickerSrc(sticker.id, !(animate && sticker.animated))}
          alt=""
          loading="lazy"
          decoding="async"
          draggable={false}
          onError={() => setFailed(true)}
          className="size-full object-contain transition-transform duration-150 group-hover/cell:scale-110 motion-reduce:transition-none motion-reduce:group-hover/cell:scale-100"
        />
      )}
    </button>
  );
}
