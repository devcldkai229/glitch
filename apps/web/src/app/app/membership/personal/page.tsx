"use client";

import { WalletCards } from "lucide-react";

import { PageHeader } from "@/components/common/layout";
import { LiveBillingView } from "@/components/subscription/live-billing-view";
import { MembershipShell } from "@/components/subscription/membership-shell";
import { useT } from "@/i18n/provider";

/** Personal plans on the live Subscription service (through the BFF). */
export default function PersonalMembershipPage() {
  const t = useT();
  return (
    <MembershipShell title={t("billing.title")}>
      <div className="mx-auto w-full max-w-5xl space-y-6 px-4 py-6 sm:px-6">
        <PageHeader icon={WalletCards} title={t("billing.title")} subtitle={t("billing.subtitle")} />
        <LiveBillingView scope="USER" />
      </div>
    </MembershipShell>
  );
}
