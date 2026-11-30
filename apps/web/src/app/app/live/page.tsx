import type { Metadata } from "next";

import { CommunityShell } from "@/components/community/community-shell";
import { LiveIndex } from "@/components/live/live-now";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("live.title"), description: t("live.subtitle") };
}

/** GLITCH Live: what is live now (GL-ADR-040). */
export default function LivePage() {
  return (
    <CommunityShell title="live.nav">
      <LiveIndex />
    </CommunityShell>
  );
}
