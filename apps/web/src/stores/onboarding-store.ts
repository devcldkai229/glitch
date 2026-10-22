import { create } from "zustand";

import {
  TOPIC_BY_KEY,
  type TopicKey,
} from "@/data/onboarding/topics";
import { defaultDicebearAvatar } from "@/lib/dicebear";

export type { TopicKey };

export type SelectedAvatar =
  | {
      type: "dicebear";
      style: string;
      seed: string;
      previewUrl: string;
    }
  | {
      type: "upload";
      previewUrl: string;
      /** Kept in memory until Go → uploads to LocalStack; never persisted as blob URL. */
      file?: File;
    };

export type OnboardingDraft = {
  displayName: string;
  username: string;
  avatar: SelectedAvatar;
  selectedTopicKeys: TopicKey[];
  currentStep: 1 | 2 | 3;
  direction: 1 | -1;
};

type OnboardingState = OnboardingDraft & {
  setDisplayName: (v: string) => void;
  setUsername: (v: string) => void;
  setAvatar: (avatar: SelectedAvatar) => void;
  toggleTopic: (key: TopicKey) => void;
  setStep: (step: 1 | 2 | 3, direction?: 1 | -1) => void;
  resetDraft: () => void;
};

function initialDraft(): OnboardingDraft {
  return {
    displayName: "",
    username: "",
    avatar: defaultDicebearAvatar(),
    selectedTopicKeys: [],
    currentStep: 1,
    direction: 1,
  };
}

export const useOnboardingStore = create<OnboardingState>((set, get) => ({
  ...initialDraft(),

  setDisplayName: (displayName) => set({ displayName }),
  setUsername: (username) => set({ username }),

  setAvatar: (avatar) => {
    const prev = get().avatar;
    if (prev.type === "upload" && prev.previewUrl.startsWith("blob:")) {
      URL.revokeObjectURL(prev.previewUrl);
    }
    set({ avatar });
  },

  toggleTopic: (key) =>
    set((state) => {
      const has = state.selectedTopicKeys.includes(key);
      return {
        selectedTopicKeys: has
          ? state.selectedTopicKeys.filter((k) => k !== key)
          : [...state.selectedTopicKeys, key],
      };
    }),

  setStep: (currentStep, direction = 1) => set({ currentStep, direction }),

  resetDraft: () => {
    const prev = get().avatar;
    if (prev.type === "upload" && prev.previewUrl.startsWith("blob:")) {
      URL.revokeObjectURL(prev.previewUrl);
    }
    set(initialDraft());
  },
}));

/** Labels for Step 3 pills and any remaining callers. */
export const TOPIC_META: Record<
  TopicKey,
  { label: string; description: string }
> = Object.fromEntries(
  Object.values(TOPIC_BY_KEY).map((t) => [
    t.key,
    { label: t.label, description: t.alt },
  ]),
) as Record<TopicKey, { label: string; description: string }>;
