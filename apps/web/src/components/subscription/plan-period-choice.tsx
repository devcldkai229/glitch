"use client";

import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { formatMinorCurrency } from "@/lib/subscription/format";

/**
 * Billing period radios. Catalog is MONTHLY-only — do not invent yearly.
 */
export function PlanPeriodChoice({
  priceMinor,
  currency = "USD",
  periodLabel = "Monthly",
}: {
  priceMinor: number;
  currency?: string;
  periodLabel?: string;
}) {
  return (
    <RadioGroup value="MONTHLY" onValueChange={() => undefined} name="billing-period">
      <RadioGroupItem value="MONTHLY">
        <span className="flex flex-col gap-0.5">
          <span className="text-[14px] font-medium text-glitch-text">
            {periodLabel}
          </span>
          <span className="text-[13px] text-glitch-muted">
            {formatMinorCurrency(priceMinor, currency)}
            <span className="text-glitch-muted"> / mo</span>
          </span>
          <span className="text-[11px] text-glitch-muted">
            Simulated price · not final
          </span>
        </span>
      </RadioGroupItem>
    </RadioGroup>
  );
}
