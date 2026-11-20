import { Suspense, type ReactNode } from "react";

import { CommunitySpaceLayoutClient } from "./space-layout-client";
import { PageSkeleton } from "@/components/common/states";

export default function CommunitySpaceLayout({
  children,
}: {
  children: ReactNode;
}) {
  return (
    <Suspense
      fallback={
        <PageSkeleton />
      }
    >
      <CommunitySpaceLayoutClient>{children}</CommunitySpaceLayoutClient>
    </Suspense>
  );
}
