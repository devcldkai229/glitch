"use client";

import { create } from "zustand";

import {
  createProfileDemoBaseline,
  PROFILE_BLOCK_CANDIDATES,
  PROFILE_DEMO_BANNER,
} from "@/data/profile/fixtures";
import type { TopicKey } from "@/data/onboarding/topics";
import type {
  BlockedUser,
  ProfileAvatar,
  ProfileDemoState,
  ProfileIdentity,
  ProfilePreferences,
} from "@/data/profile/types";

export { PROFILE_DEMO_BANNER };

type ProfileDemoStore = {
  baseline: ProfileDemoState;
  draft: ProfileDemoState;
  previewNotice: string | null;
  setIdentityDraft: (patch: Partial<ProfileIdentity>) => void;
  setAvatarDraft: (avatar: ProfileAvatar) => void;
  setInterestsDraft: (interests: TopicKey[]) => void;
  toggleInterestDraft: (key: TopicKey) => void;
  setPreferencesDraft: (patch: Partial<ProfilePreferences>) => void;
  blockUser: (candidateId: string) => { ok: true } | { ok: false; error: string };
  unblockUser: (userId: string) => void;
  commitDraft: () => void;
  discardDraft: () => void;
  resetDemo: () => void;
  clearNotice: () => void;
  isDirty: () => boolean;
};

function cloneState(s: ProfileDemoState): ProfileDemoState {
  return structuredClone(s);
}

function revokeAvatarObjectUrl(avatar: ProfileAvatar) {
  if (avatar.kind === "OBJECT" && avatar.objectUrl?.startsWith("blob:")) {
    URL.revokeObjectURL(avatar.objectUrl);
  }
}

export const useProfileDemoStore = create<ProfileDemoStore>((set, get) => {
  const initial = createProfileDemoBaseline();
  return {
    baseline: initial,
    draft: cloneState(initial),
    previewNotice: null,

    setIdentityDraft: (patch) =>
      set((s) => ({
        draft: {
          ...s.draft,
          identity: { ...s.draft.identity, ...patch },
        },
      })),

    setAvatarDraft: (avatar) => {
      const prev = get().draft.identity.avatar;
      if (prev !== avatar) revokeAvatarObjectUrl(prev);
      set((s) => ({
        draft: {
          ...s.draft,
          identity: { ...s.draft.identity, avatar },
        },
      }));
    },

    setInterestsDraft: (interests) =>
      set((s) => ({
        draft: {
          ...s.draft,
          identity: { ...s.draft.identity, interests },
        },
      })),

    toggleInterestDraft: (key) =>
      set((s) => {
        const has = s.draft.identity.interests.includes(key);
        const interests = has
          ? s.draft.identity.interests.filter((k) => k !== key)
          : [...s.draft.identity.interests, key];
        return {
          draft: {
            ...s.draft,
            identity: { ...s.draft.identity, interests },
          },
        };
      }),

    setPreferencesDraft: (patch) =>
      set((s) => ({
        draft: {
          ...s.draft,
          preferences: { ...s.draft.preferences, ...patch },
        },
      })),

    blockUser: (candidateId) => {
      const { draft } = get();
      if (candidateId === draft.identity.id) {
        return { ok: false, error: "You cannot block yourself." };
      }
      if (draft.blockedUsers.some((b) => b.id === candidateId)) {
        return { ok: false, error: "That person is already blocked." };
      }
      const cand = PROFILE_BLOCK_CANDIDATES.find((c) => c.id === candidateId);
      if (!cand) {
        return { ok: false, error: "Person not found in the demo directory." };
      }
      const row: BlockedUser = {
        id: cand.id,
        displayName: cand.displayName,
        handle: cand.handle,
        avatarUrl: cand.avatarUrl,
        blockedAt: new Date().toISOString(),
        expiresAt: null,
        reason_code: "USER_CHOICE",
      };
      set((s) => ({
        draft: {
          ...s.draft,
          blockedUsers: [row, ...s.draft.blockedUsers],
        },
      }));
      return { ok: true };
    },

    unblockUser: (userId) =>
      set((s) => ({
        draft: {
          ...s.draft,
          blockedUsers: s.draft.blockedUsers.filter((b) => b.id !== userId),
        },
      })),

    commitDraft: () =>
      set((s) => ({
        baseline: cloneState(s.draft),
        previewNotice: PROFILE_DEMO_BANNER,
      })),

    discardDraft: () => {
      const { baseline, draft } = get();
      if (draft.identity.avatar !== baseline.identity.avatar) {
        revokeAvatarObjectUrl(draft.identity.avatar);
      }
      set({ draft: cloneState(baseline), previewNotice: null });
    },

    resetDemo: () => {
      const { draft } = get();
      revokeAvatarObjectUrl(draft.identity.avatar);
      const next = createProfileDemoBaseline();
      set({
        baseline: next,
        draft: cloneState(next),
        previewNotice: null,
      });
    },

    clearNotice: () => set({ previewNotice: null }),

    isDirty: () => {
      const { baseline, draft } = get();
      return JSON.stringify(baseline) !== JSON.stringify(draft);
    },
  };
});

/** Committed (saved) view of the demo profile. */
export function useCommittedProfile() {
  return useProfileDemoStore((s) => s.baseline);
}

/** Working draft for editors. */
export function useDraftProfile() {
  return useProfileDemoStore((s) => s.draft);
}
