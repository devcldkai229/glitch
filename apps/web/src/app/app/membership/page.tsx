import type { Metadata } from "next";

import { MembershipGatewayView } from "@/components/subscription/gateway-view";
import { MembershipShell } from "@/components/subscription/membership-shell";

export const metadata: Metadata = {
  title: "Membership Studio",
  description: "Local preview of personal and community membership.",
};

export default function MembershipGatewayPage() {
  return (
    <MembershipShell title="Membership">
      <MembershipGatewayView />
    </MembershipShell>
  );
}
