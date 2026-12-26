import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { PageSkeleton } from "@/components/common/states";
import { MeetingHistory } from "@/components/meetings/meeting-history";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ channelId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meeting.history.title") };
}

async function Body({ params }: Props) {
  const { channelId } = await params;
  return <MeetingHistory channelId={channelId} />;
}

/** Meeting history of one voice channel (AI-11 Voice Memory). */
export default function MeetingHistoryRoute({ params }: Props) {
  return (
    <CommunityShell title="meeting.history.title">
      <Suspense fallback={<PageSkeleton />}>
        <Body params={params} />
      </Suspense>
    </CommunityShell>
  );
}
