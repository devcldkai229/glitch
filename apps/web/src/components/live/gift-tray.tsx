"use client";

import { useRef, useState } from "react";
import { Loader2, Sparkles } from "lucide-react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/states";
import { useBilingual } from "@/components/live/gift-overlay";
import { GiftThumb } from "@/components/live/gift-thumb";
import { CoinMark, TopupDialog } from "@/components/live/topup-dialog";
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
      <summary className="cursor-pointer text-white/55 hover:text-white">{t("live.flares.receipts")}</summary>
      {q.isPending && open ? <Loader2 className="mt-2 size-4 motion-safe:animate-spin" aria-hidden /> : null}
      {q.isError ? <ErrorState compact onRetry={() => void q.refetch()} /> : null}
      {q.data ? (
        q.data.items.length === 0 ? (
          <p className="mt-2 text-white/55">{t("live.flares.noReceipts")}</p>
        ) : (
          <ul className="mt-2 space-y-1" data-testid="gift-receipts">
            {q.data.items.map((r) => (
              <li key={r.id} className="flex items-center justify-between gap-2">
                <span className="truncate text-white/90">
                  {r.quantity}× {pick(names[r.sku]) || r.sku}
                  {r.state === "REFUNDED" ? <span className="ml-1 text-white/55">· {t("live.flares.refunded")}</span> : null}
                </span>
                <span className="shrink-0 text-white/55">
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

const PILL =
  "inline-flex items-center gap-1.5 rounded-full bg-rose-500 font-semibold text-white outline-none transition hover:bg-rose-600 focus-visible:ring-2 focus-visible:ring-rose-300 disabled:opacity-60";

/**
 * Gift tray (GL-ADR-042/043), laid out like a phone gift sheet: the Coin
 * balance with "Top up", then a grid of gifts. Hovering a gift plays its
 * effect inside its own tile (never enlarged); choosing one shows the
 * quantity and Send. A sent gift closes the tray. One Idempotency-Key per
 * intent, reused on retry, so a lost answer never charges twice. The first
 * top-up's welcome gift is sent free once.
 */
export function GiftTray({ broadcast, onSent }: { broadcast: Broadcast; onSent?: () => void }) {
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
  const [hover, setHover] = useState<string | null>(null);
  const [qty, setQty] = useState<number>(1);
  const [topup, setTopup] = useState(false);
  // The key of the intent in flight (kept after a network error for the retry).
  const intent = useRef<{ key: string; gift: string; qty: number; voucher: boolean } | null>(null);

  if (host) {
    return <p className="rounded-2xl bg-[#15161d]/95 p-4 text-sm text-white/70">{t("live.flares.hostSelf")}</p>;
  }
  if (!broadcast.gifts_enabled) {
    return <p className="rounded-2xl bg-[#15161d]/95 p-4 text-sm text-white/70">{t("live.flares.giftsOff")}</p>;
  }
  const w = wallet.data;
  const free = (g: Gift) => w?.vouchers?.find((v) => v.gift_sku === g.sku)?.uses_left ?? 0;
  const useFree = selected ? free(selected) > 0 : false;
  const amount = useFree ? 1 : qty;
  const total = selected && !useFree ? selected.price * qty : 0;
  const short = Boolean(selected) && !useFree && (w ? w.balance < total : true);

  const doSend = () => {
    if (!selected) return;
    const prev = intent.current;
    const key = prev && prev.gift === selected.id && prev.qty === amount && prev.voucher === useFree ? prev.key : crypto.randomUUID();
    intent.current = { key, gift: selected.id, qty: amount, voucher: useFree };
    const giftName = pick(selected.name);
    send.mutate(
      { gift: selected, quantity: amount, key, voucher: useFree },
      {
        onSuccess: (r) => {
          intent.current = null;
          toast.success(t("live.flares.sent", { qty: r.quantity, gift: giftName }), {
            description: typeof r.balance === "number" ? t("live.flares.sentLeft", { n: fmt.number(r.balance) }) : undefined,
          });
          setSelected(null);
          onSent?.();
        },
        onError: (err) => {
          const code = err instanceof BffError ? err.code : "";
          // A definite answer ends the intent; a network/5xx error keeps the key for the retry.
          if (err instanceof BffError && err.status < 500) intent.current = null;
          if (code === "insufficient_credits") {
            toast.error(t("live.flares.insufficient"), { action: { label: t("live.topup.open"), onClick: () => setTopup(true) } });
            return;
          }
          toast.error(
            code === "gifts_disabled"
              ? t("live.flares.giftsOff")
              : code === "not_live"
                ? t("live.flares.notLive")
                : code === "no_voucher"
                  ? t("live.flares.noVoucher")
                  : code === "idempotency_conflict"
                    ? t("live.flares.conflict")
                    : t("live.flares.failed"),
          );
        },
      },
    );
  };

  return (
    <section aria-label={t("live.flares.giftsTitle")} className="flex flex-col gap-3 rounded-2xl bg-[#15161d]/95 p-3 text-white shadow-2xl backdrop-blur-md" data-testid="gift-tray">
      <header className="flex items-center gap-2 pr-8">
        <h2 className="text-sm font-semibold">{t("live.flares.giftsTitle")}</h2>
        <span className="ml-auto inline-flex items-center gap-1 rounded-full bg-white/10 px-2 py-0.5 text-xs font-semibold tabular-nums" data-testid="flares-balance">
          <CoinMark />
          {w ? fmt.number(w.balance) : "…"}
        </span>
        <button type="button" onClick={() => setTopup(true)} className={cn(PILL, "px-2.5 py-1 text-xs")} data-testid="topup-open">
          {t("live.topup.open")}
        </button>
      </header>
      {w && !w.claimed_today && w.balance < w.cap ? (
        <button
          type="button"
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
          className="inline-flex w-fit items-center gap-1 text-xs text-amber-200 hover:text-amber-100"
        >
          <Sparkles className="size-3.5" aria-hidden /> {t("live.flares.claim", { n: fmt.number(w.daily_grant) })}
        </button>
      ) : null}
      {wallet.isError || gifts.isError ? (
        <ErrorState
          compact
          onRetry={() => {
            void wallet.refetch();
            void gifts.refetch();
          }}
        />
      ) : null}
      <div role="radiogroup" aria-label={t("live.flares.giftsTitle")} className="scroll-quiet grid max-h-[min(19rem,42dvh)] grid-cols-4 gap-1 overflow-y-auto pr-0.5">
        {gifts.isPending
          ? Array.from({ length: 8 }, (_, i) => <span key={i} className="h-24 animate-pulse rounded-xl bg-white/5" />)
          : (gifts.data?.items ?? []).map((g) => {
              const fx = effects.data?.[refKey(g.effect)];
              const on = selected?.id === g.id;
              const left = free(g);
              return (
                <button
                  key={g.id}
                  type="button"
                  role="radio"
                  aria-checked={on}
                  aria-label={`${pick(g.name)} · ${left > 0 ? t("live.flares.free", { n: left }) : t("live.flares.price", { n: fmt.number(g.price) })}`}
                  onClick={() => {
                    setSelected(on ? null : g);
                    setQty(1);
                  }}
                  onPointerEnter={() => setHover(g.id)}
                  onPointerLeave={() => setHover((h) => (h === g.id ? null : h))}
                  onFocus={() => setHover(g.id)}
                  onBlur={() => setHover((h) => (h === g.id ? null : h))}
                  className={cn(
                    "relative flex flex-col items-center gap-0.5 rounded-xl px-1 pt-1.5 pb-1 text-center outline-none transition-colors focus-visible:ring-2 focus-visible:ring-rose-300",
                    on ? "bg-white/10 ring-2 ring-rose-500" : "hover:bg-white/5",
                  )}
                  data-testid="gift-tile"
                  data-sku={g.sku}
                >
                  {left > 0 ? (
                    <span className="absolute top-1 right-1 rounded-full bg-rose-500 px-1.5 text-[9px] leading-4 font-bold">{t("live.flares.freeBadge")}</span>
                  ) : null}
                  <GiftThumb effect={fx} playing={hover === g.id || on} />
                  <span className="w-full truncate text-[11px] leading-tight text-white/90">{pick(g.name)}</span>
                  <span className="inline-flex items-center gap-0.5 text-[11px] font-semibold text-white/80 tabular-nums">
                    <CoinMark className="size-3 text-[7px]" />
                    {fmt.number(g.price)}
                  </span>
                </button>
              );
            })}
      </div>
      {selected ? (
        <div className="flex flex-wrap items-center gap-2 border-t border-white/10 pt-2">
          {useFree ? (
            <span className="text-xs text-rose-200">{t("live.flares.freeSend", { gift: pick(selected.name) })}</span>
          ) : (
            <div role="radiogroup" aria-label={t("live.flares.quantity")} className="flex gap-1">
              {GIFT_QUANTITIES.map((n) => (
                <button
                  key={n}
                  type="button"
                  role="radio"
                  aria-checked={qty === n}
                  onClick={() => setQty(n)}
                  className={cn(
                    "h-8 min-w-10 rounded-lg px-2 text-xs ring-1 ring-white/15 outline-none focus-visible:ring-2 focus-visible:ring-rose-300",
                    qty === n ? "bg-white text-black" : "text-white hover:bg-white/10",
                  )}
                >
                  ×{n}
                </button>
              ))}
            </div>
          )}
          {short ? (
            <button type="button" onClick={() => setTopup(true)} className={cn(PILL, "ml-auto h-9 px-4 text-sm")} data-testid="gift-need-more">
              {t("live.topup.needMore")}
            </button>
          ) : (
            <button type="button" disabled={send.isPending} onClick={doSend} className={cn(PILL, "ml-auto h-9 px-4 text-sm")} data-testid="gift-send">
              {send.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : null}
              {useFree ? t("live.flares.sendFree") : `${t("live.flares.send")} · ${fmt.number(total)}`}
            </button>
          )}
        </div>
      ) : null}
      <Receipts />
      <TopupDialog open={topup} onOpenChange={setTopup} />
    </section>
  );
}
