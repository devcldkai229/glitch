import type { Metadata } from "next";
import { Suspense } from "react";

import { HomeApp } from "@/app/app/home-app";
import { getT } from "@/i18n/server";
import { PageSkeleton } from "@/components/common/states";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getT();
  return { title: t("meta.home.title"), description: t("meta.home.description") };
}

function HomeFallback() {
  return (
    <PageSkeleton />
  );
}

/** Authenticated Home on live data. */
export default function AppHomePage() {
  return (
    <Suspense fallback={<HomeFallback />}>
      <HomeApp />
    </Suspense>
  );
}
