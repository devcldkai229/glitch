"use client";

import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, Clock, XCircle } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";

import { buttonVariants } from "@/components/ui/button";
import { useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { money } from "@/lib/subscription/live";
import { GW, paymentOutcomeKey, type PaymentWire } from "@/lib/subscription/payments";
import { cn } from "@/lib/utils";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Where PayOS sends the payer back. The page asks Subscription for the
 * payment (which also refreshes a pending PayOS link), every 2s until it
 * settles, so it works with or without a webhook.
 */
export function PaymentReturn() {
  const t = useT();
  const id = useSearchParams().get("payment") ?? "";
  const valid = UUID.test(id);
  const q = useQuery({
    queryKey: ["subscription", "payment", id],
    queryFn: () => bffFetch<PaymentWire>(`${GW}/payments/${id}`),
    enabled: valid,
    refetchInterval: (query) => (query.state.data?.status === "PENDING" && query.state.dataUpdateCount < 45 ? 2_000 : false),
  });
  const p = q.data;
  const ok = p?.status === "SUCCEEDED";
  const pending = !p || p.status === "PENDING";
  const Icon = ok ? CheckCircle2 : pending ? Clock : XCircle;
  const text = !valid ? t("checkout.failed") : q.isError ? t("common.somethingWrong") : p ? t(paymentOutcomeKey(p)) : t("checkout.pending");

  return (
    <div className="mx-auto flex min-h-[60vh] max-w-md flex-col items-center justify-center gap-5 px-4 text-center">
      <Icon
        className={cn("size-14", ok ? "text-glitch-success" : pending && valid && !q.isError ? "animate-pulse text-glitch-accent" : "text-glitch-danger")}
        aria-hidden
      />
      <div className="space-y-2">
        <h1 className="font-display text-2xl font-semibold text-glitch-text">{t("checkout.returnTitle")}</h1>
        <p className="text-glitch-muted" role="status" aria-live="polite">
          {text}
        </p>
        {p ? <p className="font-display text-lg text-glitch-text">{money(p.amount_minor, p.currency)}</p> : null}
      </div>
      <Link href="/app/membership/personal" className={buttonVariants({ variant: ok ? "default" : "outline" })}>
        {t("checkout.backToBilling")}
      </Link>
    </div>
  );
}
