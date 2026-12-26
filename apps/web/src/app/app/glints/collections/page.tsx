import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { CollectionsHome } from "@/components/glints/collections";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("glints.collections.title"), description: t("glints.collections.subtitle") };
}

/** Collabs and Trails of the signed-in user (GL-ADR-038 M4). */
export default function CollectionsPage() {
  return (
    <CommunityShell title="glints.nav">
      <CollectionsHome />
    </CommunityShell>
  );
}
