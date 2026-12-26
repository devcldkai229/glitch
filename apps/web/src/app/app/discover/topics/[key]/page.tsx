import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/common/states";
import { CommunityShell } from "@/components/community/community-shell";
import { TopicWorld } from "@/components/discovery/topic-world";
import { getT } from "@/i18n/server";
import { TOPIC_CATALOG } from "@/lib/discovery/visual";

type Props = { params: Promise<{ key: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { key } = await params;
  const t = await getT();
  if (!TOPIC_CATALOG.includes(key)) return { title: t("meta.discover.title") };
  return { title: t(`topics.labels.${key}`), description: t("meta.discover.description") };
}

async function TopicBody({ params }: Props) {
  const { key } = await params;
  if (!TOPIC_CATALOG.includes(key) || !key.includes(".")) notFound();
  return <TopicWorld topicKey={key} />;
}

/** Topic World (GL-ADR-033): one of the 49 catalog topics. */
export default function TopicWorldPage({ params }: Props) {
  return (
    <CommunityShell title="nav.discover">
      <Suspense fallback={<PageSkeleton />}>
        <TopicBody params={params} />
      </Suspense>
    </CommunityShell>
  );
}
