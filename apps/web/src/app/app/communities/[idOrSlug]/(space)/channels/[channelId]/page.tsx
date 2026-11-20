import type { Metadata } from "next";
import { Suspense } from "react";

import { ChannelPageClient } from "./channel-client";
import { getT } from "@/i18n/server";
import { PageSkeleton } from "@/components/common/states";

type Props = {
  params: Promise<{ idOrSlug: string; channelId: string }>;
};

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { channelId } = await params;
  const t = await getT();
  return { title: t("meta.withName", { label: t("meta.channel"), name: channelId }) };
}

async function Body({ params }: Props) {
  const { idOrSlug, channelId } = await params;
  return <ChannelPageClient idOrSlug={idOrSlug} channelId={channelId} />;
}

export default function ChannelPage({ params }: Props) {
  return (
    <Suspense
      fallback={
        <PageSkeleton />
      }
    >
      <Body params={params} />
    </Suspense>
  );
}
