import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { PageSkeleton } from "@/components/common/states";
import { MeetingReport } from "@/components/meetings/meeting-report";
import { getT } from "@/i18n/server";

type Props = { params: Promise<{ sessionId: string }> };

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meeting.report.title") };
}

async function Body({ params }: Props) {
  const { sessionId } = await params;
  return <MeetingReport sessionId={sessionId} />;
}

/** One meeting's notes (AI-11 Voice Memory); access is decided by the service. */
export default function MeetingRoute({ params }: Props) {
  return (
    <CommunityShell title="meeting.report.title">
      <Suspense fallback={<PageSkeleton />}>
        <Body params={params} />
      </Suspense>
    </CommunityShell>
  );
}
