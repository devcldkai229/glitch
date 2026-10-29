"use client";

import { create } from "zustand";

import type { ActivityTab } from "@/data/home/types";

type FeedUiState = {
  tab: ActivityTab;
  setTab: (tab: ActivityTab) => void;
  interestFilter: string | null;
  setInterestFilter: (key: string | null) => void;
  /** Local reaction toggles: `${activityId}:${emoji}` */
  reacted: Record<string, boolean>;
  toggleReaction: (activityId: string, emoji: string) => void;
  expanded: Record<string, boolean>;
  toggleExpanded: (id: string) => void;
  spotlightIndex: number;
  setSpotlightIndex: (index: number) => void;
  discussionId: string | null;
  setDiscussionId: (id: string | null) => void;
  communityPreviewId: string | null;
  setCommunityPreviewId: (id: string | null) => void;
  lightbox: { src: string; alt: string } | null;
  setLightbox: (media: { src: string; alt: string } | null) => void;
};

export const useFeedUiStore = create<FeedUiState>((set) => ({
  tab: "highlights",
  setTab: (tab) => set({ tab, interestFilter: null }),
  interestFilter: null,
  setInterestFilter: (interestFilter) => set({ interestFilter }),
  reacted: {},
  toggleReaction: (activityId, emoji) =>
    set((s) => {
      const key = `${activityId}:${emoji}`;
      return { reacted: { ...s.reacted, [key]: !s.reacted[key] } };
    }),
  expanded: {},
  toggleExpanded: (id) =>
    set((s) => ({
      expanded: { ...s.expanded, [id]: !s.expanded[id] },
    })),
  spotlightIndex: 0,
  setSpotlightIndex: (spotlightIndex) => set({ spotlightIndex }),
  discussionId: null,
  setDiscussionId: (discussionId) => set({ discussionId }),
  communityPreviewId: null,
  setCommunityPreviewId: (communityPreviewId) =>
    set({ communityPreviewId }),
  lightbox: null,
  setLightbox: (lightbox) => set({ lightbox }),
}));
