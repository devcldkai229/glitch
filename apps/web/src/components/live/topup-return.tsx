"use client";

import { useSyncExternalStore } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Clock, XCircle } from "lucide-react";

import { TOPUP_BACK_KEY } from "@/components/live/topup-dialog";
import { buttonVariants } from "@/components/ui/button";
import { flaresKeys } from "@/hooks/live/use-flares";
import { useFormat, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import type { TopupOrder } from "@/lib/live/flares";
import { cn } from "@/lib/utils";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

const noSubscribe = () => () => {};

/** The live the buyer came from (same-site paths only), else the live list. */
function readBack(): string {
  try {
    const b = sessionStorage.getItem(TOPUP_BACK_KEY);
    return b && b.startsWith("/app/") && !b.startsWith("//") ? b : "/app/live";
  } catch {
    return "/app/live";
  }
}

/**
 * Where PayOS sends the buyer back (GL-ADR-043). The page asks Commerce to
 * confirm the order; Commerce reads the payment status from PayOS (never
 * from this URL) and credits the Coins once. It retries every 2s while
 * PayOS still says pending.
 */
export function TopupReturn() {
  const t = useT();
  const fmt = useFormat();
  const qc = useQueryClient();
  const id = useSearchParams().get("order") ?? "";
  const valid = UUID.test(id);
  const back = useSyncExternalStore(noSubscribe, readBack, () => "/app/live");
  const q = useQuery({
    queryKey: ["flares", "topup", id],
    enabled: valid,
    queryFn: async () => {
      const o = await bffFetch<TopupOrder>(`/api/gw/commerce/v1/topups/${id}/confirm`, { method: "POST" });
      if (o.state === "PAID") {
        void qc.invalidateQueries({ queryKey: flaresKeys.wallet });
        void qc.invalidateQueries({ queryKey: flaresKeys.offer });
      }
      return o;
    },
    refetchInterval: (query) => (query.state.data?.state === "PENDING" && query.state.dataUpdateCount < 30 ? 2_000 : false),
  });
  const o = q.data;
  const state = !valid ? "CANCELLED" : o?.state;
  const Icon = state === "PAID" ? CheckCircle2 : state === "PENDING" || !state ? Clock : XCircle;
  const text =
    !valid || q.isError
      ? t("live.topup.failed")
      : !o
        ? t("live.topup.checking")
        : o.state === "PAID"
          ? t("live.topup.paid", { n: fmt.number(o.coins + o.bonus_coins) })
          : o.state === "CANCELLED"
            ? t("live.topup.cancelled")
            : o.state === "EXPIRED"
              ? t("live.topup.expired")
              : t("live.topup.pending");
  return (
    <div className="mx-auto flex min-h-[60vh] max-w-md flex-col items-center justify-center gap-5 px-4 text-center" data-testid="topup-return" data-state={state ?? "CHECKING"}>
      <Icon className={cn("size-14", state === "PAID" ? "text-emerald-400" : state === "PENDING" || !state ? "text-amber-300" : "text-glitch-danger")} aria-hidden />
      <div className="space-y-1">
        <h1 className="font-display text-xl font-semibold text-glitch-text">{t("live.topup.returnTitle")}</h1>
        <p className="text-sm text-glitch-muted" aria-live="polite">
          {text}
        </p>
      </div>
      <div className="flex flex-wrap justify-center gap-2">
        {o?.state === "PENDING" ? (
          <button type="button" onClick={() => void q.refetch()} className={buttonVariants({ variant: "outline" })}>
            {t("live.topup.checkAgain")}
          </button>
        ) : null}
        <Link href={back} className={buttonVariants()}>
          {t("live.topup.back")}
        </Link>
      </div>
    </div>
  );
}
