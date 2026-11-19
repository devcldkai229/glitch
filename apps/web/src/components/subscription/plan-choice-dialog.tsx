"use client";

import { useState } from "react";
import Image from "next/image";

import { PlanPeriodChoice } from "@/components/subscription/plan-period-choice";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { SubscriberType } from "@/data/subscription/types";
import { formatMinorCurrency } from "@/lib/subscription/format";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function PlanChoiceDialog({
  open,
  onOpenChange,
  subscriberType,
  subscriberId,
  fromPlanName,
  toPlanCode,
  toPlanName,
  toPriceMinor,
  mode,
  targetLabel,
  thumbSrc,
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
  /** Human identity: "You" or community name */
  targetLabel?: string;
  thumbSrc?: string;
}) {
  const changePlan = useSubscriptionPreviewStore((s) => s.changePlan);
  const [done, setDone] = useState<string | null>(null);

  const title =
    subscriberType === "USER"
      ? mode === "downgrade"
        ? "Review Free"
        : "Review Plus"
      : mode === "downgrade"
        ? "Review Community Free"
        : "Review Community Pro";

  const consequence =
    mode === "downgrade"
      ? "Scheduled for period end in this preview. Your current usage stays visible — Free caps are not enforced here."
      : mode === "upgrade"
        ? "Takes effect immediately in this local preview. No real charge."
        : "Starts from Free in this local preview (trial or Active). No real charge.";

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
      }, 900);
    }
  }

  const identity =
    targetLabel ??
    (subscriberType === "USER" ? "You (personal)" : "This community");

  return (
    <Dialog
      open={open}
      onOpenChange={(v) => {
        if (!v) setDone(null);
        onOpenChange(v);
      }}
    >
      <DialogContent className="sm:max-w-md" showCloseButton>
        <DialogHeader>
          <DialogTitle className="font-display text-xl sm:text-2xl">
            {title}
          </DialogTitle>
          <DialogDescription>
            Confirm a demo plan change for {identity}. Closing does nothing.
          </DialogDescription>
        </DialogHeader>

        <div className="flex items-center gap-3 rounded-xl border border-glitch-border/50 bg-glitch-bg/60 p-3">
          {thumbSrc ? (
            <div className="relative size-12 shrink-0 overflow-hidden rounded-lg">
              <Image src={thumbSrc} alt="" fill className="object-cover" sizes="48px" />
            </div>
          ) : (
            <div className="flex size-12 shrink-0 items-center justify-center rounded-lg bg-glitch-accent/15 font-display text-lg text-glitch-accent">
              {subscriberType === "USER" ? "U" : "C"}
            </div>
          )}
          <div className="min-w-0">
            <p className="truncate text-[14px] font-medium text-glitch-text">
              {toPlanName}
            </p>
            <p className="text-[12px] text-glitch-muted">
              {fromPlanName} → {toPlanName}
            </p>
          </div>
        </div>

        {toPriceMinor > 0 ? (
          <PlanPeriodChoice priceMinor={toPriceMinor} />
        ) : (
          <p className="rounded-xl border border-glitch-border/50 px-4 py-3 text-[13px] text-glitch-muted">
            $0 demo tier · Simulated · not final
          </p>
        )}

        <p className="text-[13px] leading-relaxed text-glitch-muted">
          {consequence}
        </p>

        {toPriceMinor > 0 ? (
          <p className="text-[12px] text-glitch-muted">
            Total{" "}
            <span className="font-medium text-glitch-text">
              {formatMinorCurrency(toPriceMinor)}
            </span>{" "}
            / mo · Simulated price · not final
          </p>
        ) : null}

        {done ? (
          <p className="text-[12px] text-glitch-accent" role="status">
            {done}
          </p>
        ) : null}

        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            Back
          </Button>
          <Button type="button" onClick={confirm}>
            {mode === "subscribe" ? "Preview activation" : "Confirm demo change"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** @deprecated Prefer PlanChoiceDialog — kept for gradual call-site migration. */
export { PlanChoiceDialog as PlanChangeSheet };
