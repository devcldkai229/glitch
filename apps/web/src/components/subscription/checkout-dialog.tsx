"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CreditCard, Landmark, Lock, QrCode } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useClickLock, usePaymentKey } from "@/hooks/payments/use-payment-action";
import { useT } from "@/i18n/provider";
import { bffFetch, BffError } from "@/lib/bff/client";
import { money, type InvoiceWire } from "@/lib/subscription/live";
import {
  brandOf,
  formatCardNumber,
  formatExpiry,
  GW,
  luhnOk,
  parseExpiry,
  paymentOutcomeKey,
  type CardWire,
  type PaymentWire,
} from "@/lib/subscription/payments";
import { cn } from "@/lib/utils";

export type Subscriber = { type: "USER" | "COMMUNITY"; id: string };

export const cardsKey = (s: Subscriber) => ["subscription", "cards", s.type, s.id] as const;

type FieldError = "number" | "expiry" | "cvc" | "holder";

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/**
 * Polls a PENDING attempt (the provider was slow: 202) until it has a
 * checkout link or a final status, for at most ~20 s.
 */
async function waitForPayment(a: PaymentWire): Promise<PaymentWire> {
  let cur = a;
  for (let i = 0; i < 12 && cur.status === "PENDING" && !cur.checkout_url; i++) {
    await sleep(1500);
    cur = await bffFetch<PaymentWire>(`${GW}/payments/${a.id}`);
  }
  return cur;
}

/**
 * Pays one invoice: PayOS (redirect to the QR / bank page) or a card (saved
 * or new). Test cards are simulated — see the notice under the form.
 */
export function CheckoutDialog({
  invoice,
  subscriber,
  open,
  onOpenChange,
  onPaid,
}: {
  invoice: InvoiceWire;
  subscriber: Subscriber;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onPaid: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [method, setMethod] = useState<"PAYOS" | "CARD">("PAYOS");
  const [cardId, setCardId] = useState<string | "new" | null>(null);
  const [number, setNumber] = useState("");
  const [expiry, setExpiry] = useState("");
  const [cvc, setCvc] = useState("");
  const [holder, setHolder] = useState("");
  const [fieldError, setFieldError] = useState<FieldError | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  // One key per intent to pay this invoice (provider + card), kept across a
  // closed dialog: a retry after a lost answer replays, never pays twice;
  // a final answer (paid, declined) retires it (GL-ADR-058).
  const keys = usePaymentKey(`checkout:${invoice.id}`);
  const guard = useClickLock();

  const cards = useQuery({
    queryKey: cardsKey(subscriber),
    queryFn: () => bffFetch<{ items: CardWire[] }>(`${GW}/payment-methods?subscriber_type=${subscriber.type}&subscriber_id=${subscriber.id}`),
    enabled: open,
  });
  const saved = cards.data?.items ?? [];
  const selected = cardId ?? saved.find((c) => c.is_default)?.id ?? (saved.length ? saved[0].id : "new");

  const pay = useMutation({
    mutationFn: async () => {
      setFieldError(null);
      setMessage(null);
      if (method === "PAYOS") {
        const a = await waitForPayment(
          await bffFetch<PaymentWire>(`${GW}/invoices/${invoice.id}/checkout`, {
            method: "POST",
            headers: { "Idempotency-Key": keys.key("PAYOS") },
            body: { provider: "PAYOS" },
          }),
        );
        if (a.checkout_url) window.location.assign(a.checkout_url);
        return a;
      }
      let pmId = selected;
      if (pmId === "new") {
        const exp = parseExpiry(expiry);
        if (!luhnOk(number)) throw Object.assign(new Error("number"), { field: "number" as const });
        if (!exp) throw Object.assign(new Error("expiry"), { field: "expiry" as const });
        if (!/^\d{3,4}$/.test(cvc)) throw Object.assign(new Error("cvc"), { field: "cvc" as const });
        if (!holder.trim()) throw Object.assign(new Error("holder"), { field: "holder" as const });
        const card = await bffFetch<CardWire>(`${GW}/payment-methods`, {
          method: "POST",
          body: {
            subscriber_type: subscriber.type,
            subscriber_id: subscriber.id,
            number,
            exp_month: exp.month,
            exp_year: exp.year,
            cvc,
            holder_name: holder,
          },
        });
        pmId = card.id;
        // The number and CVC are no longer needed in the browser either.
        setNumber("");
        setCvc("");
        void qc.invalidateQueries({ queryKey: cardsKey(subscriber) });
      }
      return waitForPayment(
        await bffFetch<PaymentWire>(`${GW}/invoices/${invoice.id}/checkout`, {
          method: "POST",
          headers: { "Idempotency-Key": keys.key(`CARD|${pmId}`) },
          body: { provider: "CARD", payment_method_id: pmId },
        }),
      );
    },
    onSuccess: (a) => {
      if (a.status === "PENDING" && !a.checkout_url) {
        // Still with the provider: keep the key (a retry replays) and say so.
        setMessage(t("checkout.stillProcessing"));
        return;
      }
      keys.retire();
      if (a.provider === "CARD" && a.status === "SUCCEEDED") {
        toast.success(t("checkout.succeeded"));
        onPaid();
        onOpenChange(false);
      } else if (a.status !== "PENDING" && a.status !== "SUCCEEDED") {
        setMessage(t(paymentOutcomeKey(a)));
      }
    },
    onError: (err: unknown) => {
      keys.settle(err);
      const field = (err as { field?: FieldError }).field;
      if (field) {
        setFieldError(field);
        return;
      }
      if (err instanceof BffError) {
        if (err.code === "CARD_INVALID") {
          setFieldError((err.details.field as FieldError) ?? "number");
          return;
        }
        if (err.code === "PAYMENT_DECLINED") {
          setMessage(t(paymentOutcomeKey(err.details as Pick<PaymentWire, "status" | "failure_code">)));
          return;
        }
        if (err.code === "INVOICE_NOT_PAYABLE") {
          setMessage(t("checkout.notPayable"));
          onPaid();
          return;
        }
        if (err.code === "PROVIDER_UNAVAILABLE" || err.status >= 500) {
          setMessage(t("checkout.unavailable"));
          return;
        }
      }
      setMessage(t("checkout.failed"));
    },
  });

  const brand = brandOf(number);
  const amount = money(invoice.total_minor, invoice.currency);

  return (
    <Dialog open={open} onOpenChange={(o) => (pay.isPending ? undefined : onOpenChange(o))}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("checkout.title", { number: invoice.number })}</DialogTitle>
          <DialogDescription>
            {t("checkout.amountDue")}: <span className="font-semibold text-glitch-text">{amount}</span>
          </DialogDescription>
        </DialogHeader>

        <div role="radiogroup" aria-label={t("checkout.method")} className="grid grid-cols-2 gap-2">
          {(
            [
              ["PAYOS", QrCode, "checkout.payos"],
              ["CARD", CreditCard, "checkout.card"],
            ] as const
          ).map(([value, Icon, label]) => (
            <button
              key={value}
              type="button"
              role="radio"
              aria-checked={method === value}
              onClick={() => setMethod(value)}
              className={cn(
                "flex items-center gap-2 rounded-lg border px-3 py-2.5 text-left text-sm transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                method === value ? "border-glitch-accent bg-glitch-accent/10 text-glitch-text" : "border-glitch-border text-glitch-muted hover:bg-glitch-surface/60",
              )}
            >
              <Icon className="size-4 shrink-0" aria-hidden />
              {t(label)}
            </button>
          ))}
        </div>

        {method === "PAYOS" ? (
          <p className="flex gap-2 rounded-lg bg-glitch-surface/60 p-3 text-sm text-glitch-muted">
            <Landmark className="mt-0.5 size-4 shrink-0 text-glitch-accent" aria-hidden />
            {t("checkout.payosHint")}
          </p>
        ) : (
          <div className="space-y-3">
            {saved.length > 0 ? (
              <fieldset className="space-y-1.5">
                <legend className="mb-1 text-xs font-medium text-glitch-muted">{t("checkout.savedCards")}</legend>
                {[...saved.map((c) => ({ id: c.id, label: t("billing.cardEnding", { brand: c.brand, last4: c.last4 }) })), { id: "new", label: t("checkout.newCard") }].map((o) => (
                  <label key={o.id} className="flex cursor-pointer items-center gap-2 rounded-lg border border-glitch-border px-3 py-2 text-sm has-[:checked]:border-glitch-accent">
                    <input type="radio" name="card" value={o.id} checked={selected === o.id} onChange={() => setCardId(o.id)} className="accent-[var(--glitch-accent)]" />
                    {o.label}
                  </label>
                ))}
              </fieldset>
            ) : null}
            {selected === "new" ? (
              <div className="grid grid-cols-2 gap-3">
                <div className="col-span-2 space-y-1">
                  <Label htmlFor="cc-number">{t("checkout.cardNumber")}</Label>
                  <div className="relative">
                    <Input
                      id="cc-number"
                      inputMode="numeric"
                      autoComplete="cc-number"
                      placeholder="4242 4242 4242 4242"
                      value={number}
                      onChange={(e) => setNumber(formatCardNumber(e.target.value))}
                      aria-invalid={fieldError === "number"}
                      className="pr-20"
                    />
                    {brand ? <span className="absolute top-1/2 right-3 -translate-y-1/2 text-[10px] font-semibold text-glitch-muted">{brand}</span> : null}
                  </div>
                  {fieldError === "number" ? <p className="text-xs text-destructive">{t("checkout.fieldErrors.number")}</p> : null}
                </div>
                <div className="space-y-1">
                  <Label htmlFor="cc-exp">{t("checkout.expiry")}</Label>
                  <Input id="cc-exp" inputMode="numeric" autoComplete="cc-exp" placeholder="MM/YY" value={expiry} onChange={(e) => setExpiry(formatExpiry(e.target.value))} aria-invalid={fieldError === "expiry"} />
                  {fieldError === "expiry" ? <p className="text-xs text-destructive">{t("checkout.fieldErrors.expiry")}</p> : null}
                </div>
                <div className="space-y-1">
                  <Label htmlFor="cc-cvc">{t("checkout.cvc")}</Label>
                  <Input id="cc-cvc" inputMode="numeric" autoComplete="cc-csc" placeholder="123" maxLength={4} value={cvc} onChange={(e) => setCvc(e.target.value.replace(/\D/g, ""))} aria-invalid={fieldError === "cvc"} />
                  {fieldError === "cvc" ? <p className="text-xs text-destructive">{t("checkout.fieldErrors.cvc")}</p> : null}
                </div>
                <div className="col-span-2 space-y-1">
                  <Label htmlFor="cc-name">{t("checkout.holder")}</Label>
                  <Input id="cc-name" autoComplete="cc-name" value={holder} onChange={(e) => setHolder(e.target.value)} aria-invalid={fieldError === "holder"} />
                  {fieldError === "holder" ? <p className="text-xs text-destructive">{t("checkout.fieldErrors.holder")}</p> : null}
                </div>
              </div>
            ) : null}
            <p className="text-[11px] leading-relaxed text-glitch-muted">{t("billing.simulatedNotice")}</p>
          </div>
        )}

        {message ? (
          <p className="rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive" role="alert">
            {message}
          </p>
        ) : null}

        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)} disabled={pay.isPending}>
            {t("common.cancel")}
          </Button>
          <Button loading={pay.isPending} onClick={() => guard(() => pay.mutateAsync())}>
            <Lock aria-hidden />
            {pay.isPending ? t("checkout.processing") : method === "PAYOS" ? t("checkout.openPayos") : t("checkout.payAmount", { amount })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
