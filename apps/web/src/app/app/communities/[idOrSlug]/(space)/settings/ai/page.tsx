import type { Metadata } from "next";
import { Suspense } from "react";

import { AiClient } from "./ai-client";
import { PageSkeleton } from "@/components/common/states";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ idOrSlug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { idOrSlug } = await params;
  const t = await getT();
  return { title: t("meta.withName", { label: t("meta.ai"), name: idOrSlug }) };
}

async function Body({ params }: Props) {
  const { idOrSlug } = await params;
  return <AiClient idOrSlug={idOrSlug} />;
}

export default function AiSettingsPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Body params={params} />
    </Suspense>
  );
}
