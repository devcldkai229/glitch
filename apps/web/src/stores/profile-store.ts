"use client";

import { create } from "zustand";

import type { TopicKey } from "@/data/onboarding/topics";
import type {
  ProfileAvatar,
  ProfileState,
  ProfileIdentity,
  ProfilePreferences,
} from "@/lib/profile/types";
import { emptyProfileState } from "@/lib/profile/types";
import { IdentityApiError } from "@/lib/api/errors";
import {
  blockUserRemote,
  loadProfileSnapshot,
  saveAvatarDicebear,
  saveAvatarObject,
  saveIdentityFields,
  saveInterests,
  savePreferences,
  unblockUserRemote,
} from "@/lib/profile/profile-repository";

type ProfileStore = {
  baseline: ProfileState;
  draft: ProfileState;
  hydrateStatus: "idle" | "loading" | "ready" | "error";
  hydrateError: string | null;
  saving: boolean;
  /** Cognito access token (from the session). */
  accessToken: string | null;
  setAccessToken: (token: string | null) => void;
  hydrate: () => Promise<void>;
  setIdentityDraft: (patch: Partial<ProfileIdentity>) => void;
  setAvatarDraft: (avatar: ProfileAvatar) => void;
  setInterestsDraft: (interests: TopicKey[]) => void;
  toggleInterestDraft: (key: TopicKey) => void;
  setPreferencesDraft: (patch: Partial<ProfilePreferences>) => void;
  blockUser: (userId: string) => Promise<{ ok: true } | { ok: false; error: string }>;
  unblockUser: (userId: string) => Promise<void>;
  /** Persist identity + avatar to Identity. Visibility is not accepted by PATCH /me yet. */
  commitIdentity: () => Promise<void>;
  /** Fields already saved on the account elsewhere (e.g. language picker): update baseline and draft. */
  applySavedIdentity: (patch: Partial<ProfileIdentity>) => void;
  commitInterests: () => Promise<void>;
  commitPreferences: () => Promise<void>;
  discardDraft: () => void;
  isDirty: () => boolean;
};

function cloneState(s: ProfileState): ProfileState {
  return structuredClone(s);
}

function revokeAvatarObjectUrl(avatar: ProfileAvatar) {
  if (avatar.kind === "OBJECT" && avatar.objectUrl?.startsWith("blob:")) {
    URL.revokeObjectURL(avatar.objectUrl);
  }
}

export const useProfileStore = create<ProfileStore>((set, get) => {
  const initial = emptyProfileState();
  return {
    baseline: initial,
    draft: cloneState(initial),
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

    blockUser: async (userId) => {
      const { draft } = get();
      if (userId === draft.identity.id) {
        return { ok: false, error: "profileSettings.blocked.self" };
      }
      if (draft.blockedUsers.some((b) => b.id === userId)) {
        return { ok: false, error: "profileSettings.blocked.already" };
      }
      try {
        set({ saving: true });
        const snap = await blockUserRemote(userId, get().accessToken);
        // Preserve local-only visibility override on draft identity
        const visibility = get().draft.identity.visibility;
        snap.identity.visibility = visibility;
        set({
          baseline: snap,
          draft: cloneState(snap),
          saving: false,
        });
        return { ok: true };
      } catch (err) {
        set({ saving: false });
        void err;
        return { ok: false, error: "profileSettings.blocked.failed" };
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
          saving: false,
        });
      } catch {
        set({ saving: false });
      }
    },

    applySavedIdentity: (patch) =>
      set((s) => ({
        baseline: { ...s.baseline, identity: { ...s.baseline.identity, ...patch } },
        draft: { ...s.draft, identity: { ...s.draft.identity, ...patch } },
      })),
    commitIdentity: async () => {
      const { draft } = get();
      set({ saving: true });
      try {
        const token = get().accessToken;
        let identity = await saveIdentityFields(draft.identity, token);
        const av = draft.identity.avatar;
        if (av.kind === "DICEBEAR") {
          identity = await saveAvatarDicebear(av.seed, av.style, token);
        } else if (av.kind === "OBJECT" && av.file) {
          identity = await saveAvatarObject(av.file, token);
        }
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
          saving: false,
        }));
      } catch (err) {
        set({ saving: false });
        throw err;
      }
    },

    discardDraft: () => {
      const { baseline, draft } = get();
      if (draft.identity.avatar !== baseline.identity.avatar) {
        revokeAvatarObjectUrl(draft.identity.avatar);
      }
      set({ draft: cloneState(baseline) });
    },

    isDirty: () => {
      const { baseline, draft } = get();
      return JSON.stringify(baseline) !== JSON.stringify(draft);
    },
  };
});

/** Committed (saved) view of the profile. */
export function useCommittedProfile() {
  return useProfileStore((s) => s.baseline);
}

/** Working draft for editors. */
export function useDraftProfile() {
  return useProfileStore((s) => s.draft);
}
