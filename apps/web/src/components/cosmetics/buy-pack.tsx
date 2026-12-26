"use client";

import { useState } from "react";
import { Loader2, ShoppingBag, Wallet as WalletIcon } from "lucide-react";
import { toast } from "sonner";

import { CoinMark, TopupDialog } from "@/components/live/topup-dialog";
import { buttonVariants } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { useBuyPack } from "@/hooks/cosmetics/use-buy-pack";
import { useClickLock, usePaymentKey } from "@/hooks/payments/use-payment-action";
import { useWallet } from "@/hooks/live/use-flares";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { cn } from "@/lib/utils";

/** "329 C": a Coin amount with the Coin mark. */
export function CoinPrice({ coins, className }: { coins: number; className?: string }) {
  const fmt = useFormat();
  return (
    <span className={cn("inline-flex items-center gap-1 tabular-nums", className)}>
      <CoinMark />
      {fmt.number(coins)}
    </span>
  );
}

/**
 * Buy a priced pack with Coins (GL-ADR-057): a confirmation with the balance
 * before and after, top-up when short, then Commerce's purchase saga. The
 * items land in the inventory; the caller decides what to do next (wear it).
 */
export function BuyPackButton({
  pack,
  name,
  coins,
  size = "lg",
  onBought,
}: {
  pack: string;
  name: string;
  coins: number;
  size?: "sm" | "lg";
  onBought?: () => void;
}) {
  const t = useT();
  const fmt = useFormat();
  const [open, setOpen] = useState(false);
  const [topup, setTopup] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const wallet = useWallet(open);
  const buy = useBuyPack();
  // One key per purchase intent, kept in sessionStorage across a closed
  // dialog or a retry after a lost answer; a final answer retires it
  // (GL-ADR-058), so a top-up then "Confirm" again is a new purchase.
  const keys = usePaymentKey(`pack:${pack}`);
  const guard = useClickLock();
  const balance = wallet.data?.balance ?? null;
  const short = balance !== null && balance < coins;

  function start() {
    setError(null);
    setOpen(true);
  }

  async function confirm() {
    setError(null);
    try {
      const o = await buy.mutateAsync({ pack, key: keys.key("") });
      if (o.state !== "PENDING" && o.state !== "PAID") keys.retire();
      if (o.state === "COMPLETED") {
        toast.success(t("cosmetics.buy.done", { name }));
        setOpen(false);
        onBought?.();
      } else if (o.failure_code === "INSUFFICIENT_COINS") {
        setError(t("cosmetics.buy.short"));
      } else if (o.state === "REFUNDED") {
        setError(t("cosmetics.buy.refunded"));
      } else {
        setError(t("cosmetics.buy.pending"));
      }
    } catch (e) {
      keys.settle(e);
      const code = e instanceof BffError ? e.code : "";
      setError(
        code === "already_owned"
          ? t("cosmetics.buy.owned")
          : code === "not_for_sale"
            ? t("cosmetics.buy.notForSale")
            : t("cosmetics.buy.failed"),
      );
    }
  }

  return (
    <>
      <button
        type="button"
        onClick={start}
        data-testid="pack-buy"
        className={cn(
          buttonVariants({ size }),
          "w-full gap-2 bg-gradient-to-r from-amber-400 to-amber-500 font-semibold text-amber-950 hover:from-amber-300 hover:to-amber-400",
        )}
      >
        <ShoppingBag className={size === "sm" ? "size-3.5" : "size-4"} aria-hidden />
        {t("cosmetics.buy.button")}
        <CoinPrice coins={coins} />
      </button>
      <Dialog open={open} onOpenChange={(o) => !buy.isPending && setOpen(o)}>
        <DialogContent className="sm:max-w-sm" data-testid="pack-buy-dialog">
          <DialogHeader>
            <DialogTitle>{t("cosmetics.buy.title", { name })}</DialogTitle>
            <DialogDescription>{t("cosmetics.buy.body")}</DialogDescription>
          </DialogHeader>
          <dl className="space-y-2 rounded-xl bg-glitch-surface-2/70 p-4 text-sm">
            <div className="flex items-center justify-between">
              <dt className="text-glitch-muted">{t("cosmetics.buy.price")}</dt>
              <dd className="font-semibold">
                <CoinPrice coins={coins} />
              </dd>
            </div>
            <div className="flex items-center justify-between">
              <dt className="text-glitch-muted">{t("cosmetics.buy.balance")}</dt>
              <dd data-testid="pack-buy-balance">{balance === null ? "…" : <CoinPrice coins={balance} />}</dd>
            </div>
            <div className="flex items-center justify-between border-t border-glitch-border/60 pt-2">
              <dt className="text-glitch-muted">{t("cosmetics.buy.after")}</dt>
              <dd className={cn("font-semibold", short && "text-rose-300")}>
                {balance === null ? "…" : short ? t("cosmetics.buy.missing", { n: fmt.number(coins - balance) }) : <CoinPrice coins={balance - coins} />}
              </dd>
            </div>
          </dl>
          {error ? (
            <p role="alert" className="text-sm text-rose-300">
              {error}
            </p>
          ) : null}
          <DialogFooter className="gap-2 sm:gap-2">
            {short ? (
              <button type="button" onClick={() => setTopup(true)} className={cn(buttonVariants(), "w-full gap-2")} data-testid="pack-buy-topup">
                <WalletIcon className="size-4" aria-hidden />
                {t("cosmetics.buy.topup")}
              </button>
            ) : (
              <button
                type="button"
                disabled={buy.isPending || balance === null}
                onClick={() => guard(confirm)}
                aria-busy={buy.isPending || undefined}
                data-testid="pack-buy-confirm"
                className={cn(buttonVariants(), "w-full gap-2 bg-amber-400 font-semibold text-amber-950 hover:bg-amber-300")}
              >
                {buy.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : null}
                {t("cosmetics.buy.confirm", { n: fmt.number(coins) })}
              </button>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <TopupDialog open={topup} onOpenChange={setTopup} />
    </>
  );
}
