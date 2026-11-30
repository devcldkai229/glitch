"use client";

import { useT } from "@/i18n/provider";
import { MAX_REVEAL_MS } from "@/lib/cosmetics/sprite-math";
import type { RenderSpec } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

const ORDERS = ["together", "effect_first", "avatar_first"] as const;

/**
 * Entrance order: the effect before the avatar and name, the reverse, or
 * both at once, plus the gap between the two parts (0 = automatic).
 */
export function RevealControl({ render, onChange }: { render: RenderSpec; onChange: (p: Partial<RenderSpec>) => void }) {
  const t = useT();
  const order = render.reveal ?? "together";
  const gap = render.reveal_ms ?? 0;
  return (
    <div className="space-y-2 rounded-xl bg-glitch-bg/40 p-3 ring-1 ring-glitch-border" data-testid="reveal-control">
      <p className="text-xs font-semibold text-glitch-text">{t("designer.effect.reveal")}</p>
      <p className="text-[11px] text-glitch-muted">{t("designer.effect.revealHint")}</p>
      <div role="radiogroup" aria-label={t("designer.effect.reveal")} className="flex flex-wrap gap-1">
        {ORDERS.map((v) => (
          <button
            key={v}
            type="button"
            role="radio"
            aria-checked={order === v}
            onClick={() => onChange(v === "together" ? { reveal: undefined, reveal_ms: undefined } : { reveal: v })}
            className={cn(
              "rounded-md px-2.5 py-1 text-xs ring-1",
              order === v ? "bg-glitch-accent text-glitch-bg ring-glitch-accent" : "text-glitch-muted ring-glitch-border hover:text-glitch-text",
            )}
          >
            {t(`designer.effect.reveal_${v}`)}
          </button>
        ))}
      </div>
      {order !== "together" ? (
        <label className="flex items-center gap-3 text-xs text-glitch-muted">
          <span className="w-20 shrink-0">{t("designer.effect.revealGap")}</span>
          <input
            type="range"
            min={0}
            max={MAX_REVEAL_MS}
            step={100}
            value={gap}
            onChange={(e) => onChange({ reveal_ms: Number(e.target.value) || undefined })}
            className="flex-1 accent-(--glitch-accent)"
            aria-label={t("designer.effect.revealGap")}
            data-testid="reveal-gap"
          />
          <span className="w-14 text-right tabular-nums">{gap ? `${(gap / 1000).toFixed(1)}s` : t("designer.effect.revealAuto")}</span>
        </label>
      ) : null}
    </div>
  );
}
