"use client";

import { useCommunityPreviewStore } from "@/stores/community-preview-store";

export function useCommunityFromSlug(idOrSlug: string) {
  const getBySlug = useCommunityPreviewStore((s) => s.getBySlug);
  const getById = useCommunityPreviewStore((s) => s.getById);
  return getBySlug(idOrSlug) ?? getById(idOrSlug);
}
