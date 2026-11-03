"use client";

import Link from "next/link";

import { Button, buttonVariants } from "@/components/ui/button";
import type { SubscriptionScenarioId } from "@/data/subscription/types";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

const USER_SCENARIOS: { id: SubscriptionScenarioId; label: string }[] = [
  { id: "user-free", label: "User FREE" },
  { id: "user-plus-active", label: "User PLUS" },
  { id: "user-plus-trial", label: "User TRIAL" },
  { id: "user-past-due", label: "User PAST_DUE" },
  { id: "user-grace", label: "User GRACE" },
  { id: "user-expired", label: "User EXPIRED" },
];

/** Thin product-page scenario switcher — full workbench lives at /ui-preview/membership-lab. */
export function MembershipDevLab() {
  const userScenario = useSubscriptionPreviewStore((s) => s.userScenario);
  const setUserScenario = useSubscriptionPreviewStore((s) => s.setUserScenario);
  const canManage = useSubscriptionPreviewStore(
    (s) => s.canManageCommunityBilling,
  );
  const setCanManage = useSubscriptionPreviewStore(
    (s) => s.setCanManageCommunityBilling,
  );
  const reset = useSubscriptionPreviewStore((s) => s.reset);
  const clock = useSubscriptionPreviewStore((s) => s.scenarioClock);

  return (
    <details className="rounded-xl border border-dashed border-glitch-border/70 bg-glitch-surface/20 px-4 py-3 text-sm">
      <summary className="cursor-pointer text-glitch-muted">
        Dev Lab · scenario clock {clock.slice(0, 10)}
      </summary>
      <div className="mt-3 flex flex-wrap gap-2">
        {USER_SCENARIOS.map((s) => (
          <Button
            key={s.id}
            type="button"
            size="sm"
            variant={userScenario === s.id ? "default" : "outline"}
            className="h-7 text-[11px]"
            onClick={() => setUserScenario(s.id)}
          >
            {s.label}
          </Button>
        ))}
      </div>
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 text-[11px]"
          onClick={() => setCanManage(!canManage)}
        >
          Community billing: {canManage ? "owner" : "member"}
        </Button>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-7 text-[11px]"
          onClick={() => reset()}
        >
          Reset scenario
        </Button>
        <Link
          href="/ui-preview/membership-lab"
          className={cn(
            buttonVariants({ variant: "outline", size: "sm" }),
            "h-7 text-[11px]",
          )}
        >
          Open Scenario Lab
        </Link>
      </div>
    </details>
  );
}
