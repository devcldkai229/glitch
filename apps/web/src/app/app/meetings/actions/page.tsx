import type { Metadata } from "next";
import { Suspense } from "react";

import { CommunityShell } from "@/components/community/community-shell";
import { PageSkeleton } from "@/components/common/states";
import { MeetingActions } from "@/components/meetings/meeting-actions";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meeting.actions.title") };
}

/** Action items assigned to me across meetings (AI-11 Voice Memory). */
export default function MeetingActionsRoute() {
  return (
    <CommunityShell title="meeting.actions.title">
      <Suspense fallback={<PageSkeleton />}>
        <MeetingActions />
      </Suspense>
    </CommunityShell>
  );
}
