"use client";

import { WalletCards } from "lucide-react";

import { PageHeader } from "@/components/common/layout";
import { LiveBillingView } from "@/components/subscription/live-billing-view";
import { MembershipShell } from "@/components/subscription/membership-shell";

/** Personal plans on the live Subscription service (through the BFF). */
export default function PersonalMembershipPage() {
  return (
    <MembershipShell title="Plans & billing">
      <div className="mx-auto w-full max-w-5xl space-y-6 px-4 py-6 sm:px-6">
        <PageHeader icon={WalletCards} title="Plans & billing" subtitle="Your personal plan, usage and invoices." />
        <LiveBillingView scope="USER" />
      </div>
    </MembershipShell>
  );
}
