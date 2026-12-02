import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { CreateWizard } from "@/components/community/create-wizard";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.create.title"), description: t("meta.create.description") };
}

export default function CreateCommunityPage() {
  return (
    <CommunityShell title="nav.createCommunity">
      <CreateWizard />
    </CommunityShell>
  );
}
