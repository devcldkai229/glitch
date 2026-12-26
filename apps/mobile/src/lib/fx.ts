/**
 * Effect triggers (GL-ADR-034/036) on the phone, the same contract as the
 * web (apps/web/src/lib/cosmetics/triggers.ts). The server decides and
 * dedups; the phone only asks when the viewer wears the effect, at most once
 * per scope per app run, and never retries a refusal. Incoming
 * `cosmetic.trigger` events land in a small store the effect host draws.
 */
import type { Loadout, Trigger } from "@glitch/client/cosmetics/types";
import { AppState } from "react-native";
import { create } from "zustand";
import { api } from "./api";
import { queryClient } from "./query";

const myLoadout = () =>
  queryClient.fetchQuery({
    queryKey: ["my-loadout"],
    staleTime: 60_000,
    queryFn: () => api<Loadout>("GET", "/api/gw/cosmetics/v1/me/loadout"),
  });

const asked = new Map<string, number>();
function onceInRun(key: string, ttlMs: number): boolean {
  const prev = asked.get(key) ?? 0;
  if (Date.now() - prev < ttlMs) return false;
  asked.set(key, Date.now());
  return true;
}

async function ask(slot: "message.first" | "community.entrance", key: string, ttlMs: number, path: string, body: object) {
  try {
    const mine = await myLoadout();
    if (!mine?.slots?.[slot]) return;
    if (!onceInRun(key, ttlMs)) return;
    await api("POST", `/api/gw/cosmetics/v1/effects/${path}`, { body });
  } catch {
    /* refused or offline: effects are optional */
  }
}

/** After a message the viewer sent in a community channel is committed. */
export function onMessageSent(channelId: string, messageId: string): void {
  void ask("message.first", `first.${channelId}`, 60 * 60_000, "first-message", { channel_id: channelId, message_id: messageId });
}

/** When the viewer opens a community. */
export function onCommunityOpened(communityId: string): void {
  void ask("community.entrance", `enter.${communityId}`, 5 * 60_000, "entrance", { community_id: communityId });
}

/** After a fresh voice join (Media confirmed the room). */
export function onVoiceJoined(channelId: string): void {
  void ask("community.entrance", `voice.${channelId}`, 2 * 60_000, "voice-join", { channel_id: channelId });
}

/* ---- Incoming ------------------------------------------------------------ */

type FxState = {
  active: Trigger[];
  push: (t: Trigger) => void;
  done: (id: string) => void;
};

const seen = new Set<string>();

export const useFx = create<FxState>((set, get) => ({
  active: [],
  push: (t) => {
    if (!t?.trigger_id || !t.render || seen.has(t.trigger_id)) return;
    // Fresh events only, and only while the app is in front.
    if (Date.parse(t.expires_at) < Date.now() || AppState.currentState !== "active") return;
    seen.add(t.trigger_id);
    if (seen.size > 500) seen.clear();
    set({ active: [...get().active.slice(-2), t] });
  },
  done: (id) => set({ active: get().active.filter((t) => t.trigger_id !== id) }),
}));
