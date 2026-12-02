import type { Metadata } from "next";
import { Suspense } from "react";

import { ChannelPageClient } from "./channel-client";
import { getT } from "@/i18n/server";
import { PageSkeleton } from "@/components/common/states";

type Props = {
  params: Promise<{ idOrSlug: string; channelId: string }>;
};

// No params here: a URL-dependent title keeps the route out of the shared prefetch shell
// (Next 16.4 "URL data in generateMetadata()"). The page heading shows the community name.
export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.channel") };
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
