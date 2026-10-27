"use client";

import { OverviewView } from "@/components/community/workspace/overview-view";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

export function OverviewPageClient({ idOrSlug }: { idOrSlug: string }) {
  const getBySlug = useCommunityPreviewStore((s) => s.getBySlug);
  const getById = useCommunityPreviewStore((s) => s.getById);
  const community = getBySlug(idOrSlug) ?? getById(idOrSlug);
  if (!community) return null;
  return <OverviewView community={community} />;
}
