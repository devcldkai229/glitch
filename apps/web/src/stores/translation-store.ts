import { create } from "zustand";

/**
 * On-demand message translations shown in the timeline (AI-10). UI state
 * only: the translation itself is cached by Interpreter (24 h, per message
 * version), so nothing here is persisted.
 */

export type TranslationEntry =
  | { state: "loading"; version?: number }
  | {
      state: "done";
      text: string;
      source: string;
      target: string;
      sameLanguage: boolean;
      flags: string[];
      showOriginal: boolean;
      /** Edited message: the version this translation belongs to. */
      version: number;
    }
  | { state: "error"; code: string };

type TranslationState = {
  byMessage: Record<string, TranslationEntry>;
  set: (messageId: string, entry: TranslationEntry) => void;
  toggleOriginal: (messageId: string) => void;
  clear: (messageId: string) => void;
  /** The message currently read aloud (one at a time). */
  speaking: string | null;
  setSpeaking: (messageId: string | null) => void;
};

export const useTranslationStore = create<TranslationState>((set) => ({
  byMessage: {},
  set: (messageId, entry) => set((s) => ({ byMessage: { ...s.byMessage, [messageId]: entry } })),
  toggleOriginal: (messageId) =>
    set((s) => {
      const e = s.byMessage[messageId];
      if (!e || e.state !== "done") return s;
      return { byMessage: { ...s.byMessage, [messageId]: { ...e, showOriginal: !e.showOriginal } } };
    }),
  clear: (messageId) =>
    set((s) => {
      const next = { ...s.byMessage };
      delete next[messageId];
      return { byMessage: next };
    }),
  speaking: null,
  setSpeaking: (speaking) => set({ speaking }),
}));
