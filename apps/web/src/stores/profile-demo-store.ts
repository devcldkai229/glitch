"use client";

import { create } from "zustand";

import {
  createProfileDemoBaseline,
  PROFILE_BLOCK_CANDIDATES,
  PROFILE_DEMO_BANNER,
} from "@/data/profile/fixtures";
import type { TopicKey } from "@/data/onboarding/topics";
import type {
  ProfileAvatar,
  ProfileDemoState,
  ProfileIdentity,
  ProfilePreferences,
} from "@/data/profile/types";
import { IdentityApiError } from "@/lib/api/errors";
import {
  blockUserRemote,
  loadProfileSnapshot,
  requestDeletionRemote,
  resetProfileMockBackend,
  saveAvatarDicebear,
  saveAvatarObject,
  saveIdentityFields,
  saveInterests,
  savePreferences,
  unblockUserRemote,
} from "@/lib/profile/profile-repository";

export { PROFILE_DEMO_BANNER };

type ProfileDemoStore = {
  baseline: ProfileDemoState;
  draft: ProfileDemoState;
  previewNotice: string | null;
  hydrateStatus: "idle" | "loading" | "ready" | "error";
  hydrateError: string | null;
  saving: boolean;
  /** Cognito access token for live profile; ignored in mock mode. */
  accessToken: string | null;
  setAccessToken: (token: string | null) => void;
  hydrate: () => Promise<void>;
  setIdentityDraft: (patch: Partial<ProfileIdentity>) => void;
  setAvatarDraft: (avatar: ProfileAvatar) => void;
  setInterestsDraft: (interests: TopicKey[]) => void;
  toggleInterestDraft: (key: TopicKey) => void;
  setPreferencesDraft: (patch: Partial<ProfilePreferences>) => void;
  blockUser: (
    candidateId: string,
  ) => Promise<{ ok: true } | { ok: false; error: string }>;
  unblockUser: (userId: string) => Promise<void>;
  /** Persist identity + avatar via mock Identity APIs. Visibility stays local-only. */
  commitIdentity: () => Promise<void>;
  commitInterests: () => Promise<void>;
  commitPreferences: () => Promise<void>;
  /** Local-only commit for draft sections not yet pushed (e.g. after hydrate). */
  applyLocalBaseline: () => void;
  requestDeletionDemo: () => Promise<string>;
  discardDraft: () => void;
  resetDemo: () => Promise<void>;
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
    hydrateStatus: "idle",
    hydrateError: null,
    saving: false,
    accessToken: null,

    setAccessToken: (token) => set({ accessToken: token }),

    hydrate: async () => {
      set({ hydrateStatus: "loading", hydrateError: null });
      try {
        const snap = await loadProfileSnapshot(get().accessToken);
        set({
          baseline: snap,
          draft: cloneState(snap),
          hydrateStatus: "ready",
          hydrateError: null,
        });
      } catch (err) {
        const msg =
          err instanceof IdentityApiError
            ? err.message
            : err instanceof Error
              ? err.message
              : "Failed to load profile";
        set({ hydrateStatus: "error", hydrateError: msg });
      }
    },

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

    blockUser: async (candidateId) => {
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
      try {
        set({ saving: true });
        const snap = await blockUserRemote(candidateId, get().accessToken);
        // Preserve local-only visibility override on draft identity
        const visibility = get().draft.identity.visibility;
        snap.identity.visibility = visibility;
        set({
          baseline: snap,
          draft: cloneState(snap),
          previewNotice: PROFILE_DEMO_BANNER,
          saving: false,
        });
        return { ok: true };
      } catch (err) {
        set({ saving: false });
        const msg =
          err instanceof IdentityApiError
            ? err.message
            : "Could not block user";
        return { ok: false, error: msg };
      }
    },

    unblockUser: async (userId) => {
      set({ saving: true });
      try {
        const snap = await unblockUserRemote(userId, get().accessToken);
        const visibility = get().draft.identity.visibility;
        snap.identity.visibility = visibility;
        set({
          baseline: snap,
          draft: cloneState(snap),
          previewNotice: PROFILE_DEMO_BANNER,
          saving: false,
        });
      } catch {
        set({ saving: false });
      }
    },

    commitIdentity: async () => {
      const { draft } = get();
      set({ saving: true });
      try {
        const token = get().accessToken;
        let identity = await saveIdentityFields(draft.identity, token);
        const av = draft.identity.avatar;
        if (av.kind === "DICEBEAR") {
          identity = await saveAvatarDicebear(av.seed, av.style, token);
        } else if (av.kind === "OBJECT") {
          identity = await saveAvatarObject(av.previewUrl, token);
        }
        // profile_visibility is not accepted by PATCH /me — keep local-only
        identity = {
          ...identity,
          visibility: draft.identity.visibility,
        };
        set((s) => {
          const nextBaseline = {
            ...s.baseline,
            identity,
          };
          return {
            baseline: nextBaseline,
            draft: {
              ...s.draft,
              identity,
            },
            previewNotice: PROFILE_DEMO_BANNER,
            saving: false,
          };
        });
      } catch (err) {
        set({ saving: false });
        throw err;
      }
    },

    commitInterests: async () => {
      const keys = get().draft.identity.interests;
      set({ saving: true });
      try {
        const saved = await saveInterests(keys, get().accessToken);
        set((s) => {
          const identity = { ...s.draft.identity, interests: saved };
          const baseline = { ...s.baseline, identity };
          return {
            baseline,
            draft: { ...s.draft, identity },
            previewNotice: PROFILE_DEMO_BANNER,
            saving: false,
          };
        });
      } catch (err) {
        set({ saving: false });
        throw err;
      }
    },

    commitPreferences: async () => {
      const prefs = get().draft.preferences;
      set({ saving: true });
      try {
        const saved = await savePreferences(prefs, get().accessToken);
        set((s) => ({
          baseline: { ...s.baseline, preferences: saved },
          draft: { ...s.draft, preferences: saved },
          previewNotice: PROFILE_DEMO_BANNER,
          saving: false,
        }));
      } catch (err) {
        set({ saving: false });
        throw err;
      }
    },

    applyLocalBaseline: () =>
      set((s) => ({
        baseline: cloneState(s.draft),
        previewNotice: PROFILE_DEMO_BANNER,
      })),

    requestDeletionDemo: async () => {
      const key = crypto.randomUUID();
      set({ saving: true });
      try {
        const { snap } = await requestDeletionRemote(key, get().accessToken);
        const visibility = get().draft.identity.visibility;
        snap.identity.visibility = visibility;
        set({
          baseline: snap,
          draft: cloneState(snap),
          saving: false,
        });
        return "Deletion request submitted to Identity.";
      } catch (err) {
        set({ saving: false });
        if (err instanceof IdentityApiError) return err.message;
        return "Could not create deletion request.";
      }
    },

    discardDraft: () => {
      const { baseline, draft } = get();
      if (draft.identity.avatar !== baseline.identity.avatar) {
        revokeAvatarObjectUrl(draft.identity.avatar);
      }
      set({ draft: cloneState(baseline), previewNotice: null });
    },

    resetDemo: async () => {
      const { draft, accessToken } = get();
      revokeAvatarObjectUrl(draft.identity.avatar);
      resetProfileMockBackend();
      set({ hydrateStatus: "loading" });
      const snap = await loadProfileSnapshot(accessToken);
      set({
        baseline: snap,
        draft: cloneState(snap),
        previewNotice: null,
        hydrateStatus: "ready",
        hydrateError: null,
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
