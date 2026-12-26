import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { GlintFlow } from "@/components/glints/glint-flow";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("glints.flow.title"), description: t("glints.subtitle") };
}

/** Glint Flow (GL-ADR-038). */
export default function GlintsPage() {
  return (
    <CommunityShell title="glints.nav">
      <GlintFlow />
    </CommunityShell>
  );
}
