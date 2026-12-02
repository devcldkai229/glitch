"use client";

/**
 * Client side of the effect triggers (GL-ADR-034). The server decides and
 * dedups (membership, committed message, Redis claims); the client only asks
 * when the viewer actually wears the effect, at most once per scope per tab
 * session, and never retries a refusal.
 */

import { create } from "zustand";

import { bffFetch } from "@/lib/bff/client";
import type { Loadout, Trigger } from "@/lib/cosmetics/types";

let mine: Loadout | null = null;
let loaded = false;
let pendingCommunity: string | null = null;

/** Kept fresh by the cosmetics layer (MyLoadoutBridge). */
export function rememberMyLoadout(l: Loadout | null | undefined) {
  if (l === undefined) return;
  mine = l;
  loaded = true;
  if (pendingCommunity) {
    const c = pendingCommunity;
    pendingCommunity = null;
    onCommunityOpened(c);
  }
}

function onceInSession(key: string, ttlMs: number): boolean {
  try {
    const prev = Number(window.sessionStorage.getItem(key) ?? 0);
    if (Date.now() - prev < ttlMs) return false;
    window.sessionStorage.setItem(key, String(Date.now()));
  } catch {
    /* storage blocked: the server still dedups */
  }
  return true;
}

/** After a message the viewer sent is committed (top-level, community channel). */
export function onMessageSent(channelId: string, messageId: string) {
  if (!mine?.slots["message.first"]) return;
  if (!onceInSession(`glitch.fx.first.${channelId}`, 60 * 60_000)) return;
  void bffFetch("/api/gw/cosmetics/v1/effects/first-message", {
    method: "POST",
    body: { channel_id: channelId, message_id: messageId },
  }).catch(() => undefined);
}

/** When the viewer opens a community workspace. */
export function onCommunityOpened(communityId: string) {
  if (!loaded) {
    pendingCommunity = communityId; // the page opened before the loadout arrived
    return;
  }
  if (!mine?.slots["community.entrance"]) return;
  if (!onceInSession(`glitch.fx.enter.${communityId}`, 5 * 60_000)) return;
  void bffFetch("/api/gw/cosmetics/v1/effects/entrance", { method: "POST", body: { community_id: communityId } }).catch(
    () => undefined,
  );
}

/**
 * After the viewer joins a voice channel (fresh join, not a reconnect): their
 * entrance plays for the community (GL-ADR-036). Media confirms the room.
 */
export function onVoiceJoined(channelId: string) {
  if (!mine?.slots["community.entrance"]) return;
  if (!onceInSession(`glitch.fx.voice.${channelId}`, 2 * 60_000)) return;
  void bffFetch("/api/gw/cosmetics/v1/effects/voice-join", { method: "POST", body: { channel_id: channelId } }).catch(() => undefined);
}

/** Play an effect locally (Studio / Designer Studio previews); never sent anywhere. */
export function previewTrigger(t: Omit<Trigger, "trigger_id" | "expires_at" | "revision" | "item">) {
  useFxStore.getState().push({
    ...t,
    item: "preview",
    revision: 0,
    trigger_id: `preview-${Date.now()}-${Math.random().toString(36).slice(2)}`,
    expires_at: new Date(Date.now() + 8_000).toISOString(),
  });
}

/* ---- Incoming triggers ---------------------------------------------------- */

type FxState = {
  active: Trigger[];
  seen: Set<string>;
  push: (t: Trigger) => void;
  done: (id: string) => void;
};

export const useFxStore = create<FxState>((set, get) => ({
  active: [],
  seen: new Set(),
  push: (t) => {
    const { seen, active } = get();
    if (!t?.trigger_id || seen.has(t.trigger_id)) return;
    // Fresh events only: an old trigger (reconnect, slow tab) is dropped.
    if (Date.parse(t.expires_at) < Date.now()) return;
    if (document.visibilityState === "hidden") return;
    seen.add(t.trigger_id);
    if (seen.size > 500) seen.clear();
    set({ active: [...active.slice(-4), t] });
  },
  done: (id) => set({ active: get().active.filter((t) => t.trigger_id !== id) }),
}));
