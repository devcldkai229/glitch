"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";

import { useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";
import type { BillingWire } from "@/lib/subscription/live";

/**
 * How many communities you own against your plan (display only: Community
 * enforces the limit and answers 409 QUOTA_EXCEEDED when it is reached).
 */
export function OwnedCommunityQuotaHint() {
  const t = useT();
  const q = useQuery({
    queryKey: bffKeys.billing("USER"),
    queryFn: ({ signal }) => bffFetch<BillingWire>("/api/bff/billing?scope=USER", { signal }),
    staleTime: 60_000,
  });
  const usage = q.data?.overview.usage.find((u) => u.feature === "community.owned_max");
  if (!usage || usage.limit == null) return null;
  const full = usage.consumed >= usage.limit;

  return (
    <p className="text-xs text-glitch-muted">
      {t("createCommunity.ownedQuota", { used: usage.consumed, limit: usage.limit })}
      {full ? (
        <>
          {" "}
          {t("createCommunity.ownedQuotaFull")}{" "}
          <Link href="/app/membership/personal" className="text-glitch-accent underline">
            {t("createCommunity.upgrade")}
          </Link>
        </>
      ) : null}
    </p>
  );
}
