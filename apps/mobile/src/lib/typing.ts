/**
 * Who is typing, per channel. Entries expire after 6 seconds (the server
 * sends at most one typing frame per 3 seconds per user). Screens select
 * only their channel, so typing elsewhere re-renders nothing.
 */
import { create } from "zustand";

const TTL_MS = 6_000;

type TypingState = {
  byChannel: Record<string, Record<string, number>>;
  add: (channelId: string, userId: string) => void;
  clear: (channelId: string, userId: string) => void;
};

export const useTyping = create<TypingState>((set) => ({
  byChannel: {},
  add: (channelId, userId) =>
    set((s) => ({ byChannel: { ...s.byChannel, [channelId]: { ...s.byChannel[channelId], [userId]: Date.now() + TTL_MS } } })),
  clear: (channelId, userId) =>
    set((s) => {
      const ch = s.byChannel[channelId];
      if (!ch || !(userId in ch)) return s;
      const { [userId]: _gone, ...rest } = ch;
      return { byChannel: { ...s.byChannel, [channelId]: rest } };
    }),
}));

/** Sweeps expired entries; started once by the realtime provider. */
export function sweepTyping(): void {
  const now = Date.now();
  const s = useTyping.getState().byChannel;
  let changed = false;
  const next: Record<string, Record<string, number>> = {};
  for (const [ch, users] of Object.entries(s)) {
    const kept: Record<string, number> = {};
    for (const [u, until] of Object.entries(users)) {
      if (until > now) kept[u] = until;
      else changed = true;
    }
    next[ch] = kept;
  }
  if (changed) useTyping.setState({ byChannel: next });
}
