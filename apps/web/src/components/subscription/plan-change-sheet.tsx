"use client";

import { useState } from "react";

import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import type { SubscriberType } from "@/data/subscription/types";
import { formatMinorCurrency } from "@/lib/subscription/format";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function PlanChangeSheet({
  open,
  onOpenChange,
  subscriberType,
  subscriberId,
  fromPlanName,
  toPlanCode,
  toPlanName,
  toPriceMinor,
  mode,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  subscriberType: SubscriberType;
  subscriberId: string;
  fromPlanName: string;
  toPlanCode: string;
  toPlanName: string;
  toPriceMinor: number;
  mode: "upgrade" | "downgrade" | "subscribe";
}) {
  const changePlan = useSubscriptionPreviewStore((s) => s.changePlan);
  const [done, setDone] = useState<string | null>(null);

  function confirm() {
    const res = changePlan({
      subscriberType,
      subscriberId,
      planCode: toPlanCode,
    });
    setDone(res.message);
    if (res.ok) {
      window.setTimeout(() => {
        onOpenChange(false);
        setDone(null);
      }, 1200);
    }
  }

  const consequence =
    mode === "downgrade"
      ? "Takes effect at period end. Current usage above Free caps stays as a decision preview only — not enforced here."
      : mode === "upgrade"
        ? "Takes effect immediately in this local preview."
        : "Starts trial or Active from Free in this local preview.";

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="right"
        className="w-full border-glitch-border bg-glitch-bg sm:max-w-md"
      >
        <SheetHeader>
          <SheetTitle className="font-display text-left text-xl">
            Confirm plan change
          </SheetTitle>
        </SheetHeader>
        <div className="mt-6 space-y-4 px-1 text-sm">
          <p className="text-glitch-muted">
            Paying for:{" "}
            <span className="text-glitch-text">
              {subscriberType === "USER" ? "You (personal)" : `Community ${subscriberId}`}
            </span>
          </p>
          <div className="rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-4">
            <p className="text-glitch-text">
              {fromPlanName} → <strong>{toPlanName}</strong>
            </p>
            <p className="mt-2 text-[12px] text-glitch-muted">{consequence}</p>
            {toPriceMinor > 0 ? (
              <p className="mt-3 text-[12px] text-amber-100/90">
                Simulated estimate{" "}
                {formatMinorCurrency(toPriceMinor)} — not a charge.
              </p>
            ) : (
              <p className="mt-3 text-[12px] text-glitch-muted">$0 demo tier.</p>
            )}
          </div>
          {done ? (
            <p className="text-xs text-glitch-accent" role="status">
              {done}
            </p>
          ) : null}
          <div className="flex gap-2 pt-2">
            <Button type="button" onClick={confirm}>
              Update preview
            </Button>
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
            >
              Cancel
            </Button>
          </div>
        </div>
      </SheetContent>
    </Sheet>
  );
}
