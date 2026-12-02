"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CreditCard, Star, Trash2 } from "lucide-react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/states";
import { cardsKey, type Subscriber } from "@/components/subscription/checkout-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { GW, type CardWire } from "@/lib/subscription/payments";

/** Saved cards: the default one pays renewals. New cards are added at checkout. */
export function PaymentMethods({ subscriber }: { subscriber: Subscriber }) {
  const t = useT();
  const qc = useQueryClient();
  const key = cardsKey(subscriber);
  const q = useQuery({
    queryKey: key,
    queryFn: () => bffFetch<{ items: CardWire[] }>(`${GW}/payment-methods?subscriber_type=${subscriber.type}&subscriber_id=${subscriber.id}`),
  });
  const act = useMutation({
    mutationFn: (v: { kind: "default" | "remove"; id: string }) =>
      v.kind === "default"
        ? bffFetch(`${GW}/payment-methods/${v.id}/default`, { method: "POST" })
        : bffFetch(`${GW}/payment-methods/${v.id}`, { method: "DELETE" }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: key }),
    onError: () => toast.error(t("common.somethingWrong")),
  });
  const cards = q.data?.items ?? [];

  return (
    <section aria-labelledby="pm-h" className="space-y-4">
      <div>
        <h3 id="pm-h" className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
          <CreditCard className="size-4 text-glitch-accent" aria-hidden /> {t("billing.paymentMethods")}
        </h3>
        <p className="mt-1 text-sm text-glitch-muted">{t("billing.autoRenewHint")}</p>
      </div>
      <div className="rounded-2xl border border-glitch-border/70 bg-glitch-surface">
        {q.isPending ? (
          <div className="h-16 animate-pulse rounded-2xl bg-glitch-surface-2/40" />
        ) : cards.length === 0 ? (
          <EmptyState compact icon={CreditCard} title={t("billing.noCards")} />
        ) : (
          <ul className="divide-y divide-glitch-border/50">
            {cards.map((c) => (
              <li key={c.id} className="flex flex-wrap items-center gap-3 px-5 py-3">
                <span className="flex h-8 w-12 items-center justify-center rounded-md bg-glitch-surface-2 text-[10px] font-bold tracking-wide text-glitch-text">
                  {c.brand === "MASTERCARD" ? "MC" : c.brand}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block text-sm text-glitch-text">{t("billing.cardEnding", { brand: c.brand, last4: c.last4 })}</span>
                  <span className="block text-xs text-glitch-muted">
                    {t("billing.expires", { month: String(c.exp_month).padStart(2, "0"), year: String(c.exp_year).slice(-2) })} · {c.holder_name}
                  </span>
                </span>
                {c.is_default ? (
                  <Badge variant="secondary">{t("billing.defaultCard")}</Badge>
                ) : (
                  <Button size="sm" variant="ghost" disabled={act.isPending} onClick={() => act.mutate({ kind: "default", id: c.id })}>
                    <Star aria-hidden /> {t("billing.makeDefault")}
                  </Button>
                )}
                <Button
                  size="icon"
                  variant="ghost"
                  aria-label={t("billing.removeCard")}
                  title={t("billing.removeCard")}
                  disabled={act.isPending}
                  onClick={() => act.mutate({ kind: "remove", id: c.id })}
                >
                  <Trash2 aria-hidden />
                </Button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}
