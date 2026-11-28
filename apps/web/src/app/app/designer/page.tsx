import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { DesignerStudio } from "@/components/designer/designer-studio";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("designer.title"), description: t("designer.subtitle") };
}

/** Designer Studio (GL-ADR-035). Cosmetics enforces the designer role. */
export default function DesignerPage() {
  return (
    <CommunityShell title="designer.title">
      <DesignerStudio />
    </CommunityShell>
  );
}
