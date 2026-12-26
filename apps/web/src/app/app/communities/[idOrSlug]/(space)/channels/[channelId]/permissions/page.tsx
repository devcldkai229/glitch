import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionsClient } from "./permissions-client";
import { PageSkeleton } from "@/components/common/states";
import { getT } from "@/i18n/server";

type Props = {
  params: Promise<{ idOrSlug: string; channelId: string }>;
};

// No params here: a URL-dependent title keeps the route out of the shared prefetch shell
// (Next 16.4 "URL data in generateMetadata()"). The page heading shows the community name.
export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.channelPermissions") };
}

async function Body({ params }: Props) {
  const { idOrSlug, channelId } = await params;
  return <PermissionsClient idOrSlug={idOrSlug} channelId={channelId} />;
}

export default function ChannelPermissionsPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Body params={params} />
    </Suspense>
  );
}
