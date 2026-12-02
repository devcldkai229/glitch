"use client";

import { useState } from "react";
import { CreditCard, Gift as GiftIcon, Loader2, QrCode, Sparkles } from "lucide-react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/states";
import { useBilingual } from "@/components/live/gift-overlay";
import { GiftThumb } from "@/components/live/gift-thumb";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useConfirmTopup, useGiftEffects, useTopup, useTopupOffer } from "@/hooks/live/use-flares";
import { useClickLock, usePaymentKey } from "@/hooks/payments/use-payment-action";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { cardOk, formatCardNumber, formatExpiry, refKey, type CardForm, type TopupMethod } from "@/lib/live/flares";
import { cn } from "@/lib/utils";

/** Where to come back after PayOS (the live the viewer was on). */
export const TOPUP_BACK_KEY = "glitch.topup.back";

/** The Coin mark used next to amounts. */
export function CoinMark({ className }: { className?: string }) {
  return (
    <span
      className={cn("inline-grid size-4 shrink-0 place-items-center rounded-full bg-gradient-to-br from-amber-300 to-amber-500 text-[9px] font-black text-amber-950 ring-1 ring-amber-200/60", className)}
      aria-hidden
    >
      C
    </span>
  );
}

/**
 * Coin top-up (GL-ADR-043): the first top-up offer (bonus Coins and one free
 * welcome gift), the Coin packages, then PayOS or a card. A card payment is
 * simulated and credited at once; PayOS opens its checkout and Commerce
 * credits after reading the payment status from PayOS.
 */
export function TopupDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const t = useT();
  const fmt = useFormat();
  const pick = useBilingual();
  const offer = useTopupOffer(open);
  const topup = useTopup();
  const confirm = useConfirmTopup();
  const welcome = offer.data?.welcome_gift ?? null;
  const fx = useGiftEffects(welcome ? [welcome.effect] : []);
  const [pkg, setPkg] = useState<string | null>(null);
  const [method, setMethod] = useState<TopupMethod>("CARD");
  const [card, setCard] = useState<CardForm>({ number: "", cvc: "", name: "", expiry: "" });
  const [touched, setTouched] = useState(false);
  // One key per intent (package, method, card), kept in sessionStorage so a
  // closed dialog or a retry after a lost answer is never a second charge;
  // a final answer retires it (GL-ADR-058).
  const keys = usePaymentKey("topup");
  const guard = useClickLock();
  const busy = topup.isPending || confirm.isPending;

  const packages = offer.data?.packages ?? [];
  const chosen = packages.find((p) => p.code === pkg) ?? packages[Math.min(4, packages.length - 1)] ?? null;
  const methods = offer.data?.methods ?? ["CARD"];
  const vnd = (n: number) => fmt.money(n, "VND");
  const cardValid = cardOk(card);
  const canPay = Boolean(chosen) && !busy && (method === "PAYOS" || cardValid);

  const pay = () => {
    if (!chosen) return;
    setTouched(true);
    if (method === "CARD" && !cardValid) return;
    const digits = card.number.replace(/\s/g, "");
    const sig = `${chosen.code}|${method}|${method === "CARD" ? digits.slice(-4) : ""}`;
    return topup.mutateAsync(
      { pkg: chosen.code, method, card: method === "CARD" ? { ...card, number: digits } : undefined, key: keys.key(sig) },
      {
        onSuccess: async (o) => {
          // PENDING without a link: the provider was slow; ask again (Payment reconciles).
          for (let i = 0; i < 10 && o.state === "PENDING" && !o.checkout_url; i++) {
            await new Promise((r) => setTimeout(r, 1500));
            o = await confirm.mutateAsync(o.id).catch(() => o);
          }
          if (o.state === "PENDING" && !o.checkout_url) {
            toast.message(t("checkout.stillProcessing"));
            return;
          }
          keys.retire();
          if (o.state !== "PAID" && o.state !== "PENDING") {
            toast.error(o.state === "REFUNDED" ? t("live.topup.refunded") : t("live.topup.failed"));
            return;
          }
          if (o.state === "PAID") {
            toast.success(t("live.topup.done", { n: fmt.number(o.coins + o.bonus_coins) }), {
              description: o.welcome_gift_sku && welcome ? t("live.topup.welcomeGranted", { gift: pick(welcome.name) }) : undefined,
            });
            setCard({ number: "", cvc: "", name: "", expiry: "" });
            setTouched(false);
            onOpenChange(false);
            return;
          }
          if (o.checkout_url) {
            try {
              sessionStorage.setItem(TOPUP_BACK_KEY, window.location.pathname + window.location.search);
            } catch {
              /* coming back to the wallet page is fine too */
            }
            window.location.assign(o.checkout_url);
          }
        },
        onError: (err) => {
          keys.settle(err);
          const code = err instanceof BffError ? err.code : "";
          toast.error(
            code === "card_invalid"
              ? t("live.topup.cardInvalid")
              : code === "card_expired"
                ? t("live.topup.cardExpired")
                : code === "card_declined"
                  ? t("live.topup.cardDeclined")
                : code === "payos_unavailable"
                  ? t("live.topup.payosOff")
                  : t("live.topup.failed"),
          );
        },
      },
    );
  };

  return (
    <Dialog open={open} onOpenChange={(o) => (busy ? undefined : onOpenChange(o))}>
      <DialogContent className="max-h-[92dvh] grid-cols-[minmax(0,1fr)] gap-0 overflow-x-hidden overflow-y-auto bg-glitch-bg p-0 sm:max-w-lg" data-testid="topup-dialog">
        {offer.data?.first_topup ? (
          <div className="space-y-3 bg-gradient-to-b from-rose-500 via-pink-500/90 to-pink-500/0 px-5 pt-6 pb-4 text-white">
            <div>
              <DialogTitle className="font-display text-2xl font-bold">{t("live.topup.firstTitle")}</DialogTitle>
              <DialogDescription className="text-sm text-white/85">{t("live.topup.firstSub")}</DialogDescription>
            </div>
            <ul className="space-y-2 rounded-2xl bg-white/90 p-3 text-glitch-bg shadow-sm" data-testid="topup-first-offer">
              <li className="flex items-center gap-3">
                <span className="grid size-12 shrink-0 place-items-center rounded-xl bg-amber-100">
                  <Sparkles className="size-6 text-amber-500" aria-hidden />
                </span>
                <span>
                  <span className="block text-sm font-semibold">{t("live.topup.bonusTitle", { pct: offer.data.bonus_percent })}</span>
                  <span className="block text-xs text-neutral-600">{t("live.topup.bonusBody", { pct: offer.data.bonus_percent })}</span>
                </span>
              </li>
              {welcome ? (
                <li className="flex items-center gap-3">
                  <span className="grid size-12 shrink-0 place-items-center rounded-xl bg-pink-100">
                    <GiftThumb effect={fx.data?.[refKey(welcome.effect)]} playing={false} className="size-11" />
                  </span>
                  <span>
                    <span className="block text-sm font-semibold">{t("live.topup.giftTitle", { gift: pick(welcome.name) })}</span>
                    <span className="block text-xs text-neutral-600">{t("live.topup.giftBody")}</span>
                  </span>
                </li>
              ) : null}
            </ul>
          </div>
        ) : (
          <div className="px-5 pt-6 pb-2">
            <DialogTitle className="font-display text-xl font-semibold text-glitch-text">{t("live.topup.title")}</DialogTitle>
            <DialogDescription className="text-sm text-glitch-muted">{t("live.topup.sub")}</DialogDescription>
          </div>
        )}

        <div className="space-y-4 px-5 pt-2 pb-5">
          {offer.isError ? <ErrorState compact onRetry={() => void offer.refetch()} /> : null}
          <section className="space-y-2">
            <h3 className="text-base font-semibold text-glitch-text">{t("live.topup.getCoins")}</h3>
            <div role="radiogroup" aria-label={t("live.topup.getCoins")} className="-mx-1 flex snap-x gap-2 overflow-x-auto px-1 pb-1" data-testid="topup-packages">
              {offer.isPending
                ? Array.from({ length: 3 }, (_, i) => <span key={i} className="h-24 w-32 shrink-0 animate-pulse rounded-xl bg-glitch-surface" />)
                : packages.map((p) => {
                    const on = chosen?.code === p.code;
                    return (
                      <button
                        key={p.code}
                        type="button"
                        role="radio"
                        aria-checked={on}
                        onClick={() => setPkg(p.code)}
                        className={cn(
                          "flex w-32 shrink-0 snap-start flex-col items-center gap-1 rounded-xl border-2 px-2 pt-3 pb-2 text-center outline-none transition focus-visible:ring-2 focus-visible:ring-glitch-accent",
                          on ? "border-rose-500 bg-rose-500/10" : "border-glitch-border bg-glitch-surface hover:border-glitch-muted/50",
                        )}
                        data-testid="topup-package"
                        data-code={p.code}
                      >
                        <span className="flex items-center gap-1 text-base font-bold text-glitch-text tabular-nums">
                          <CoinMark />
                          {fmt.number(p.coins)}
                          {p.bonus > 0 ? <span className="text-rose-400">+{fmt.number(p.bonus)}</span> : null}
                        </span>
                        <span className="text-xs text-glitch-muted tabular-nums">{vnd(p.amount_vnd)}</span>
                      </button>
                    );
                  })}
            </div>
          </section>

          <section className="space-y-2">
            <h3 className="text-sm font-semibold text-glitch-text">{t("live.topup.method")}</h3>
            <div role="radiogroup" aria-label={t("live.topup.method")} className="grid grid-cols-2 gap-2">
              {(["CARD", "PAYOS"] as const).map((m) => {
                const available = methods.includes(m);
                const on = method === m;
                return (
                  <button
                    key={m}
                    type="button"
                    role="radio"
                    aria-checked={on}
                    disabled={!available}
                    onClick={() => setMethod(m)}
                    className={cn(
                      "flex items-center gap-2 rounded-xl border-2 px-3 py-2.5 text-left text-sm outline-none transition focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-50",
                      on ? "border-rose-500 bg-rose-500/10 text-glitch-text" : "border-glitch-border bg-glitch-surface text-glitch-muted hover:text-glitch-text",
                    )}
                    data-testid={`topup-method-${m}`}
                  >
                    {m === "CARD" ? <CreditCard className="size-4" aria-hidden /> : <QrCode className="size-4" aria-hidden />}
                    <span className="min-w-0">
                      <span className="block font-medium">{t(`live.topup.methods.${m}`)}</span>
                      <span className="block text-[11px] text-glitch-muted">{t(`live.topup.methodsHint.${m}`)}</span>
                    </span>
                  </button>
                );
              })}
            </div>
          </section>

          {method === "CARD" ? (
            <section className="grid grid-cols-2 gap-3" aria-label={t("live.topup.cardTitle")} data-testid="topup-card-form">
              <div className="col-span-2 space-y-1.5">
                <Label htmlFor="card-number">{t("live.topup.cardNumber")}</Label>
                <Input
                  id="card-number"
                  inputMode="numeric"
                  autoComplete="cc-number"
                  placeholder="4242 4242 4242 4242"
                  value={card.number}
                  aria-invalid={touched && !cardOk({ ...card, cvc: "000", name: "AA", expiry: "12/99" })}
                  onChange={(e) => setCard((c) => ({ ...c, number: formatCardNumber(e.target.value) }))}
                />
              </div>
              <div className="col-span-2 space-y-1.5">
                <Label htmlFor="card-name">{t("live.topup.cardName")}</Label>
                <Input
                  id="card-name"
                  autoComplete="cc-name"
                  maxLength={80}
                  placeholder={t("live.topup.cardNamePh")}
                  value={card.name}
                  aria-invalid={touched && card.name.trim().length < 2}
                  onChange={(e) => setCard((c) => ({ ...c, name: e.target.value.toUpperCase() }))}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="card-expiry">{t("live.topup.cardExpiry")}</Label>
                <Input
                  id="card-expiry"
                  inputMode="numeric"
                  autoComplete="cc-exp"
                  placeholder="12/26"
                  value={card.expiry}
                  aria-invalid={touched && !/^\d{2}\/\d{2}$/.test(card.expiry)}
                  onChange={(e) => setCard((c) => ({ ...c, expiry: formatExpiry(e.target.value) }))}
                />
                <p className="text-[11px] text-glitch-muted">{t("live.topup.cardExpiryHint")}</p>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="card-cvc">{t("live.topup.cardCvc")}</Label>
                <Input
                  id="card-cvc"
                  inputMode="numeric"
                  autoComplete="cc-csc"
                  placeholder="123"
                  maxLength={4}
                  value={card.cvc}
                  aria-invalid={touched && !/^\d{3,4}$/.test(card.cvc)}
                  onChange={(e) => setCard((c) => ({ ...c, cvc: e.target.value.replace(/\D/g, "").slice(0, 4) }))}
                />
              </div>
              {touched && !cardValid ? (
                <p className="col-span-2 text-xs text-glitch-danger" role="alert">
                  {t("live.topup.cardInvalid")}
                </p>
              ) : null}
            </section>
          ) : (
            <p className="rounded-xl bg-glitch-surface p-3 text-xs text-glitch-muted ring-1 ring-glitch-border">{t("live.topup.payosNote")}</p>
          )}

          <p className="text-[11px] text-glitch-muted">{t("live.topup.terms")}</p>
          <button
            type="button"
            onClick={() => guard(pay)}
            disabled={busy || (!canPay && !(method === "CARD" && !touched))}
            aria-busy={busy || undefined}
            className="flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-rose-500 text-base font-semibold text-white outline-none transition hover:bg-rose-600 focus-visible:ring-2 focus-visible:ring-rose-300 disabled:opacity-60"
            data-testid="topup-pay"
          >
            {busy ? <Loader2 className="size-5 motion-safe:animate-spin" aria-hidden /> : <CoinMark className="size-5 text-[11px]" />}
            {chosen
              ? t("live.topup.pay", { n: fmt.number(chosen.coins + chosen.bonus), amount: vnd(chosen.amount_vnd) })
              : t("live.topup.choose")}
          </button>
          {welcome && offer.data?.first_topup ? (
            <p className="flex items-center justify-center gap-1 text-[11px] text-glitch-muted">
              <GiftIcon className="size-3" aria-hidden /> {t("live.topup.giftFootnote", { gift: pick(welcome.name) })}
            </p>
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  );
}
