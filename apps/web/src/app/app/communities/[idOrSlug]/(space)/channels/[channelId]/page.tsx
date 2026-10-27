import type { Metadata } from "next";
import { Suspense } from "react";

import { ChannelPageClient } from "./channel-client";

type Props = {
  params: Promise<{ idOrSlug: string; channelId: string }>;
};

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { channelId } = await params;
  return {
    title: `Channel · ${channelId}`,
    description: "Community channel workspace — fixture preview.",
  };
}

async function Body({ params }: Props) {
  const { idOrSlug, channelId } = await params;
  return <ChannelPageClient idOrSlug={idOrSlug} channelId={channelId} />;
}

export default function ChannelPage({ params }: Props) {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-[40vh] items-center justify-center text-sm text-glitch-muted">
          Loading channel…
        </div>
      }
    >
      <Body params={params} />
    </Suspense>
  );
}
