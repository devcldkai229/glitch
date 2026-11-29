import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { PageSkeleton } from "@/components/common/states";
import { GlintDetail } from "@/components/glints/glint-detail";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ id: string }> };

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("glints.title") };
}

async function Body({ params }: Props) {
  const { id } = await params;
  return <GlintDetail id={id} />;
}

/** One shared Glint (deep link). */
export default function GlintPage({ params }: Props) {
  return (
    <CommunityShell title="glints.nav">
      <Suspense fallback={<PageSkeleton />}>
        <Body params={params} />
      </Suspense>
    </CommunityShell>
  );
}
