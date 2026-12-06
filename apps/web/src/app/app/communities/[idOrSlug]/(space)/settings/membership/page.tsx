import type { Metadata } from "next";
import { Suspense } from "react";

import { MembershipClient } from "./membership-client";
import { PageSkeleton } from "@/components/common/states";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  const t = await getT();
  return { title: t("meta.withName", { label: t("meta.membership"), name: idOrSlug }) };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <MembershipClient idOrSlug={idOrSlug} />;
}

export default function CommunityMembershipPage({ params }: Props) {
  return (
    <Suspense
      fallback={<PageSkeleton />}
    >
      <Body params={params} />
    </Suspense>
  );
}
