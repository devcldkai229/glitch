"use client";

import { useState } from "react";
import { useReducedMotion } from "motion/react";

import type { MessageSticker as Sticker } from "@/data/community/types";
import { useLocale } from "@/i18n/provider";
import { stickerSrc } from "@/lib/stickers/stickers";

/**
 * A sticker in the timeline: no bubble, transparent, at most 160px (emoji 96px)
 * with the source aspect ratio, so it never shifts the layout while loading.
 * Reduced-motion users see the static frame.
 */
export function MessageSticker({ sticker, size = "md" }: { sticker: Sticker; size?: "md" | "sm" }) {
  const locale = useLocale();
  const reduced = useReducedMotion();
  const [failed, setFailed] = useState(false);
  const isEmoji = Boolean(sticker.emoji);
  const max = size === "sm" ? (isEmoji ? 64 : 112) : isEmoji ? 96 : 160;
  const ratio = sticker.width > 0 && sticker.height > 0 ? sticker.width / sticker.height : 1;
  const w = ratio >= 1 ? max : Math.round(max * ratio);
  const h = ratio >= 1 ? Math.round(max / ratio) : max;
  const name = (locale === "vi" ? sticker.nameVi : sticker.name) || sticker.name;
  const title = sticker.packName ? `${name} · ${sticker.packName}` : name;

  if (failed) {
    return (
      <span className="mt-1 inline-flex items-center rounded-lg bg-glitch-surface/60 px-2 py-1 text-xs text-glitch-muted" title={title}>
        {sticker.emoji ?? "🖼"} {name}
      </span>
    );
  }
  return (
    // eslint-disable-next-line @next/next/no-img-element -- same-origin, immutable, already sized
    <img
      src={stickerSrc(sticker.id, reduced || !sticker.animated)}
      alt={name}
      title={title}
      width={w}
      height={h}
      loading="lazy"
      decoding="async"
      draggable={false}
      onError={() => setFailed(true)}
      className="mt-1 block select-none object-contain"
      style={{ width: w, height: h }}
    />
  );
}
