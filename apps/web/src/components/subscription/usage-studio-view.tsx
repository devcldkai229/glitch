"use client";

import Link from "next/link";

import { PreviewBanner } from "@/components/subscription/preview-banner";
import { UsageMeter } from "@/components/subscription/usage-meter";
import { buttonVariants } from "@/components/ui/button";
import type { FeatureKey, SubscriberType } from "@/data/subscription/types";
import { formatIsoDate } from "@/lib/subscription/format";
import {
  entitlementFor,
  isExhausted,
  usageFor,
} from "@/lib/subscription/selectors";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

const USER_METERS: Array<{
  key: FeatureKey;
  label: string;
  unit: "count" | "tokens";
  availability?: "PLANNED";
}> = [
  { key: "community.owned_max", label: "Owned communities", unit: "count" },
  {
    key: "ai.tokens_month",
    label: "AI tokens",
    unit: "tokens",
    availability: "PLANNED",
  },
];

const COMMUNITY_METERS: Array<{
  key: FeatureKey;
  label: string;
  unit: "count" | "mb";
  availability?: "PLANNED";
}> = [
  { key: "community.member_limit", label: "Members", unit: "count" },
  { key: "community.channel_max", label: "Channels", unit: "count" },
  { key: "message.attachment_max_mb", label: "Attachment max", unit: "mb" },
  { key: "upload.storage_mb_month", label: "Storage / month", unit: "mb" },
  {
    key: "media.live_minutes_month",
    label: "Live minutes",
    unit: "count",
    availability: "PLANNED",
  },
  {
    key: "ai.tokens_month",
    label: "AI pool",
    unit: "count",
    availability: "PLANNED",
  },
];

export function UsageStudioView({
  subscriberType,
  subscriberId,
  backHref,
  title,
}: {
  subscriberType: SubscriberType;
  subscriberId: string;
  backHref: string;
  title: string;
}) {
  const state = useSubscriptionPreviewStore();
  const meters =
    subscriberType === "USER" ? USER_METERS : COMMUNITY_METERS;
  const anyExhausted = meters.some((m) => {
    if (m.availability === "PLANNED") return false;
    const ent = entitlementFor(state, subscriberType, subscriberId, m.key);
    const u = usageFor(state, subscriberType, subscriberId, m.key);
    return isExhausted(
      u?.consumed ?? 0,
      u?.reserved ?? 0,
      ent?.hardLimit ?? null,
    );
  });

  return (
    <div className="space-y-6 p-6">
      <PreviewBanner />
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          {title}
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          Consumed, reserved, and remaining are exact concepts. Unlimited, not
          metered, and planned are different states.
        </p>
        {anyExhausted ? (
          <p className="mt-2 rounded-lg border border-red-400/30 bg-red-500/5 px-3 py-2 text-xs text-red-100/90">
            At least one quota is exhausted — further actions that require that
            capacity stay disabled until reset or a higher plan (preview).
          </p>
        ) : null}
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        {meters.map((m) => {
          const ent = entitlementFor(
            state,
            subscriberType,
            subscriberId,
            m.key,
          );
          const u = usageFor(state, subscriberType, subscriberId, m.key);
          return (
            <UsageMeter
              key={m.key}
              label={m.label}
              unit={m.unit}
              consumed={u?.consumed ?? 0}
              reserved={u?.reserved ?? 0}
              hardLimit={ent?.hardLimit ?? null}
              availability={m.availability ?? ent?.availability}
              resetLabel={u ? formatIsoDate(u.periodEnd) : undefined}
            />
          );
        })}
      </div>
      <Link href={backHref} className={cn(buttonVariants({ variant: "ghost" }))}>
        Back
      </Link>
    </div>
  );
}
