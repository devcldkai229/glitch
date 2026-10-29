"use client";

import type { ReactNode } from "react";
import { usePathname } from "next/navigation";

import { WorkspaceLayout } from "@/components/community/workspace/workspace-layout";

export function CommunitySpaceLayoutClient({
  children,
}: {
  children: ReactNode;
}) {
  const pathname = usePathname();
  const match = pathname.match(/^\/app\/communities\/([^/]+)/);
  const idOrSlug = match?.[1] ? decodeURIComponent(match[1]) : "";

  return <WorkspaceLayout idOrSlug={idOrSlug}>{children}</WorkspaceLayout>;
}
