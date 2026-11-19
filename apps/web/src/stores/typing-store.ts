import { create } from "zustand";

/** How long a typing signal stays visible (server sends at most one per 3s). */
export const TYPING_TTL_MS = 6_000;

type TypingState = {
  /** channelId → userId → expiry (ms epoch) */
  byChannel: Record<string, Record<string, number>>;
  add: (channelId: string, userId: string, now?: number) => void;
  /** A message from the user ends their indicator at once. */
  clear: (channelId: string, userId: string) => void;
};

export const useTypingStore = create<TypingState>((set) => ({
  byChannel: {},
  add: (channelId, userId, now = Date.now()) =>
    set((s) => ({
      byChannel: { ...s.byChannel, [channelId]: { ...s.byChannel[channelId], [userId]: now + TYPING_TTL_MS } },
    })),
  clear: (channelId, userId) =>
    set((s) => {
      const ch = { ...s.byChannel[channelId] };
      delete ch[userId];
      return { byChannel: { ...s.byChannel, [channelId]: ch } };
    }),
}));

/** User ids typing in a channel at `now`, oldest signal first. */
export function activeTypers(entries: Record<string, number> | undefined, now: number, exclude?: string | null): string[] {
  if (!entries) return [];
  return Object.entries(entries)
    .filter(([id, exp]) => exp > now && id !== exclude)
    .sort((a, b) => a[1] - b[1])
    .map(([id]) => id);
}
