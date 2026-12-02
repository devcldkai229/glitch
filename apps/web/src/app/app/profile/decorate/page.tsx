import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { StudioView } from "@/components/cosmetics/studio-view";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("cosmetics.studio.title"), description: t("cosmetics.studio.subtitle") };
}

/** Decorate Studio (GL-ADR-034). */
export default function DecoratePage() {
  return (
    <CommunityShell title="cosmetics.studio.title">
      <StudioView />
    </CommunityShell>
  );
}
