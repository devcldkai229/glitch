import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { CreateWizard } from "@/components/community/create-wizard";

export const metadata: Metadata = {
  title: "Create community",
  description: "Create a GLITCH community — local preview only.",
};

export default function CreateCommunityPage() {
  return (
    <CommunityShell title="Create">
      <CreateWizard />
    </CommunityShell>
  );
}
