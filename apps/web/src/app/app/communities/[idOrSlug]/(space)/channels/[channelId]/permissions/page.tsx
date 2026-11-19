import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionsClient } from "./permissions-client";
import { PageSkeleton } from "@/components/common/states";

type Props = {
  params: Promise<{ idOrSlug: string; channelId: string }>;
};

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { channelId } = await params;
  return { title: `Permissions · ${channelId}` };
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
