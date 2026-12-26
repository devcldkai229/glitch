import type { Metadata } from "next";
import { Suspense } from "react";

import { DailyDigestView } from "@/components/catchup/daily-digest-view";
import { PageSkeleton } from "@/components/common/states";
import { getT } from "@/i18n/server";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.dailyDigest") };
}

/** The daily digest (AI-5): ?date=YYYY-MM-DD, today in the user's zone by default. */
export default function DailyDigestPage() {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <DailyDigestView />
    </Suspense>
  );
}
