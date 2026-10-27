"use client";

import { ManageView } from "@/components/community/workspace/manage-view";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

export function ManagePageClient({ idOrSlug }: { idOrSlug: string }) {
  const getBySlug = useCommunityPreviewStore((s) => s.getBySlug);
  const getById = useCommunityPreviewStore((s) => s.getById);
  const community = getBySlug(idOrSlug) ?? getById(idOrSlug);
  if (!community) return null;
  return <ManageView community={community} />;
}
