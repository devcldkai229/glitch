import type { Metadata } from "next";
import { Suspense } from "react";

import { RulesClient } from "./rules-client";
import { PageSkeleton } from "@/components/common/states";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  const t = await getT();
  return { title: t("meta.withName", { label: t("meta.rules"), name: idOrSlug }) };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <RulesClient idOrSlug={idOrSlug} />;
}

export default function RulesSettingsPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Body params={params} />
    </Suspense>
  );
}
