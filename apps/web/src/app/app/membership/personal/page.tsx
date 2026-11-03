import type { Metadata } from "next";

import { MembershipShell } from "@/components/subscription/membership-shell";
import { PersonalExploreView } from "@/components/subscription/personal-explore-view";

export const metadata: Metadata = {
  title: "Personal membership",
};

export default function PersonalMembershipExplorePage() {
  return (
    <MembershipShell title="Personal plans">
      <PersonalExploreView />
    </MembershipShell>
  );
}
