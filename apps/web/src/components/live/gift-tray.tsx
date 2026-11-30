"use client";

import { useRef, useState } from "react";
import { Clapperboard, Gift as GiftIcon, Loader2, Sparkles } from "lucide-react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/states";
import { Sprite } from "@/components/cosmetics/sprite";
import { isAnimationKey } from "@/components/cosmetics/svga-movie";
import { isVideoKey, videoFileUrl } from "@/components/cosmetics/video-movie";
import { useBilingual } from "@/components/live/gift-overlay";
import { Button } from "@/components/ui/button";
import { useClaimDaily, useGiftEffects, useGifts, useReceipts, useSendGift, useWallet } from "@/hooks/live/use-flares";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { GIFT_QUANTITIES, refKey, type Gift } from "@/lib/live/flares";
import type { Broadcast } from "@/lib/live/types";
import { cn } from "@/lib/utils";

/** Receipts of the viewer's own gifts (collapsed by default). */
function Receipts() {
  const t = useT();
  const fmt = useFormat();
  const pick = useBilingual();
  const [open, setOpen] = useState(false);
  const q = useReceipts(open);
  const gifts = useGifts();
  const names = Object.fromEntries((gifts.data?.items ?? []).map((g) => [g.sku, g.name]));
  return (
    <details className="text-xs" onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}>
      <summary className="cursor-pointer text-glitch-muted hover:text-glitch-text">{t("live.flares.receipts")}</summary>
      {q.isPending && open ? <Loader2 className="mt-2 size-4 motion-safe:animate-spin" aria-hidden /> : null}
      {q.isError ? <ErrorState compact onRetry={() => void q.refetch()} /> : null}
      {q.data ? (
        q.data.items.length === 0 ? (
          <p className="mt-2 text-glitch-muted">{t("live.flares.noReceipts")}</p>
        ) : (
          <ul className="mt-2 space-y-1" data-testid="gift-receipts">
            {q.data.items.map((r) => (
              <li key={r.id} className="flex items-center justify-between gap-2">
                <span className="truncate text-glitch-text">
                  {r.quantity}× {pick(names[r.sku]) || r.sku}
                  {r.state === "REFUNDED" ? <span className="ml-1 text-glitch-muted">· {t("live.flares.refunded")}</span> : null}
                </span>
                <span className="shrink-0 text-glitch-muted">
                  {t("live.flares.price", { n: fmt.number(r.total) })} · {fmt.relative(r.created_at)}
                </span>
              </li>
            ))}
          </ul>
        )
      ) : null}
    </details>
  );
}

/**
 * Flares gift tray under the player (GL-ADR-042): balance, the free daily
 * grant, the gift catalog with each pinned effect, quantity and send. One
 * Idempotency-Key per intent, reused on retry, so a lost answer never charges
 * twice. Simulated credits only.
 */
export function GiftTray({ broadcast }: { broadcast: Broadcast }) {
  const t = useT();
  const fmt = useFormat();
  const pick = useBilingual();
  const host = broadcast.role === "HOST";
  const wallet = useWallet(!host);
  const gifts = useGifts(!host);
  const effects = useGiftEffects((gifts.data?.items ?? []).map((g) => g.effect));
  const claim = useClaimDaily();
  const send = useSendGift(broadcast.id);
  const [selected, setSelected] = useState<Gift | null>(null);
  const [qty, setQty] = useState<number>(1);
  // The key of the intent in flight (kept after a network error for the retry).
  const intent = useRef<{ key: string; gift: string; qty: number } | null>(null);

  if (host) {
    return <p className="rounded-2xl border border-glitch-border bg-glitch-surface p-4 text-sm text-glitch-muted">{t("live.flares.hostSelf")}</p>;
  }
  if (!broadcast.gifts_enabled) {
    return <p className="rounded-2xl border border-glitch-border bg-glitch-surface p-4 text-sm text-glitch-muted">{t("live.flares.giftsOff")}</p>;
  }
  const w = wallet.data;
  const doSend = () => {
    if (!selected) return;
    if (!intent.current || intent.current.gift !== selected.id || intent.current.qty !== qty) {
      intent.current = { key: crypto.randomUUID(), gift: selected.id, qty };
    }
    const giftName = pick(selected.name);
    send.mutate(
      { gift: selected, quantity: qty, key: intent.current.key },
      {
        onSuccess: (r) => {
          intent.current = null;
          toast.success(t("live.flares.sent", { qty: r.quantity, gift: giftName }), {
            description: typeof r.balance === "number" ? t("live.flares.sentLeft", { n: fmt.number(r.balance) }) : undefined,
          });
        },
        onError: (err) => {
          const code = err instanceof BffError ? err.code : "";
          // A definite answer ends the intent; a network/5xx error keeps the key for the retry.
          if (err instanceof BffError && err.status < 500) intent.current = null;
          toast.error(
            code === "insufficient_credits"
              ? t("live.flares.insufficient")
              : code === "gifts_disabled"
                ? t("live.flares.giftsOff")
                : code === "not_live"
                  ? t("live.flares.notLive")
                  : code === "idempotency_conflict"
                    ? t("live.flares.conflict")
                    : t("live.flares.failed"),
          );
        },
      },
    );
  };
  const total = selected ? selected.price * qty : 0;
  return (
    <section aria-label={t("live.flares.title")} className="space-y-3 rounded-2xl border border-glitch-border bg-glitch-surface p-4" data-testid="gift-tray">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="flex items-center gap-1.5 text-sm font-semibold text-glitch-text">
            <GiftIcon className="size-4" aria-hidden /> {t("live.flares.title")}
            <span className="ml-1 rounded-full bg-glitch-surface-2 px-2 py-0.5 text-xs font-medium" data-testid="flares-balance">
              {w ? t("live.flares.balance", { n: fmt.number(w.balance) }) : "…"}
            </span>
          </h2>
          <p className="text-[11px] text-glitch-muted">{t("live.flares.simulated")}</p>
        </div>
        {w && !w.claimed_today && w.balance < w.cap ? (
          <Button
            size="sm"
            variant="outline"
            disabled={claim.isPending}
            onClick={() =>
              claim.mutate(undefined, {
                onSuccess: (g) =>
                  g.granted > 0
                    ? toast.success(t("live.flares.granted", { n: fmt.number(g.granted) }))
                    : toast.message(g.already_claimed ? t("live.flares.claimed") : t("live.flares.capped", { n: fmt.number(w.cap) })),
                onError: () => toast.error(t("live.flares.failed")),
              })
            }
          >
            <Sparkles aria-hidden /> {t("live.flares.claim", { n: fmt.number(w.daily_grant) })}
          </Button>
        ) : w ? (
          <span className="text-[11px] text-glitch-muted">{w.balance >= w.cap ? t("live.flares.capped", { n: fmt.number(w.cap) }) : t("live.flares.claimed")}</span>
        ) : null}
      </header>
      {wallet.isError || gifts.isError ? (
        <ErrorState
          compact
          onRetry={() => {
            void wallet.refetch();
            void gifts.refetch();
          }}
        />
      ) : null}
      <div role="radiogroup" aria-label={t("live.flares.title")} className="grid grid-cols-4 gap-2">
        {(gifts.data?.items ?? []).map((g) => {
          const fx = effects.data?.[refKey(g.effect)];
          const on = selected?.id === g.id;
          return (
            <button
              key={g.id}
              type="button"
              role="radio"
              aria-checked={on}
              aria-label={`${pick(g.name)} · ${t("live.flares.price", { n: fmt.number(g.price) })}`}
              onClick={() => setSelected(g)}
              className={cn(
                "flex flex-col items-center gap-1 rounded-xl p-1.5 text-center outline-none ring-1 ring-glitch-border/60 transition hover:bg-glitch-surface-2 focus-visible:ring-2 focus-visible:ring-glitch-accent",
                on && "bg-glitch-surface-2 ring-2 ring-glitch-accent",
              )}
            >
              <span className="grid size-12 place-items-center overflow-hidden">
                {fx && isVideoKey(fx.render.asset) ? (
                  // eslint-disable-next-line @next/next/no-img-element -- same-origin poster of a designer upload
                  <img src={videoFileUrl(fx.render.asset, "poster.png") ?? ""} alt="" className="max-h-12 max-w-12 object-contain" />
                ) : fx && isAnimationKey(fx.render.asset) ? (
                  <Clapperboard className="size-6 text-amber-300" aria-hidden />
                ) : fx ? (
                  <Sprite asset={fx.render.asset} mode="static" scale={1} className="max-h-12 max-w-12" />
                ) : (
                  <GiftIcon className="size-5 text-glitch-muted" aria-hidden />
                )}
              </span>
              <span className="w-full truncate text-[11px] text-glitch-text">{pick(g.name)}</span>
              <span className="text-[10px] text-glitch-muted">{fmt.number(g.price)}</span>
            </button>
          );
        })}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs text-glitch-muted">{t("live.flares.quantity")}</span>
        <div role="radiogroup" aria-label={t("live.flares.quantity")} className="flex gap-1">
          {GIFT_QUANTITIES.map((n) => (
            <button
              key={n}
              type="button"
              role="radio"
              aria-checked={qty === n}
              onClick={() => setQty(n)}
              className={cn(
                "h-8 min-w-10 rounded-lg px-2 text-xs ring-1 ring-glitch-border/60 outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                qty === n ? "bg-glitch-accent text-white" : "text-glitch-text hover:bg-glitch-surface-2",
              )}
            >
              ×{n}
            </button>
          ))}
        </div>
        <Button className="ml-auto" disabled={!selected || send.isPending || (w ? w.balance < total : true)} onClick={doSend} data-testid="gift-send">
          {send.isPending ? <Loader2 className="motion-safe:animate-spin" aria-hidden /> : <GiftIcon aria-hidden />}
          {selected ? `${t("live.flares.send")} · ${fmt.number(total)}` : t("live.flares.send")}
        </Button>
      </div>
      <Receipts />
    </section>
  );
}
