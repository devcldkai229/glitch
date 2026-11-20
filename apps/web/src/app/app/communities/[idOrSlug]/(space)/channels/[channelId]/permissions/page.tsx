import type { Metadata } from "next";
import { Suspense } from "react";

import { PermissionsClient } from "./permissions-client";
import { PageSkeleton } from "@/components/common/states";
import { getT } from "@/i18n/server";

type Props = {
  params: Promise<{ idOrSlug: string; channelId: string }>;
};

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { channelId } = await params;
  const t = await getT();
  return { title: t("meta.withName", { label: t("meta.channelPermissions"), name: channelId }) };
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
