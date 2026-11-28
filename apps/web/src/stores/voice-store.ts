import { create } from "zustand";

import type { ProfileRef } from "@/lib/community/mappers";
import type { MediaFailure } from "@/lib/voice/media-errors";
import { DEFAULT_PREFS, type VoicePrefs } from "@/lib/voice/prefs";
import { applyEvent, applySnapshot, type Rosters, type VoiceParticipantWire } from "@/lib/voice/roster";

/**
 * Voice UI state (GL-ADR-032). The LiveKit Room itself lives in
 * `lib/voice/controller.ts`, outside React, so the call survives every page
 * change; this store only mirrors what the UI shows.
 */

export type VoiceStatus = "idle" | "joining" | "connecting" | "connected" | "reconnecting";
export type VoiceQuality = "excellent" | "good" | "poor" | "lost" | "unknown";

export type VoiceTarget = {
  channelId: string;
  channelName: string;
  communityId: string;
  communitySlug: string;
  communityName: string;
};

export type VoiceData = {
  status: VoiceStatus;
  target: VoiceTarget | null;
  /** Channel being joined (spinner on that row). */
  joiningChannelId: string | null;
  selfId: string | null;
  canSpeak: boolean;
  selfMute: boolean;
  selfDeaf: boolean;
  serverMute: boolean;
  serverDeaf: boolean;
  /** Push-to-talk key held (mic open in PTT mode). */
  pttHeld: boolean;
  /** PTT mode while the tab is not focused: the key cannot be read. */
  pttBlurred: boolean;
  /** Why the microphone cannot be used (null = fine). */
  micUnavailable: Exclude<MediaFailure, "cancelled" | "unknown"> | "unknown" | null;
  /** Local video (GL-ADR-032 Phase 2). */
  cameraOn: boolean;
  screenOn: boolean;
  /** A camera / screen start in progress (button spinner). */
  videoPending: "camera" | "screen" | null;
  /** Bumped when the module-scope video track registry changes. */
  videoVersion: number;
  /** User whose screen share this tab subscribes to (null = none). */
  watching: string | null;
  /** Last connection failure the dock offers a retry for. */
  lastFailure: "RTC_UNREACHABLE" | "UNAVAILABLE" | null;
  needsAudioUnlock: boolean;
  quality: VoiceQuality;
  /** userId → speaking now. */
  speaking: Record<string, true>;
  rosters: Rosters;
  /** channelId → ISO time the room's current conversation started. */
  roomSince: Record<string, string>;
  profiles: Record<string, ProfileRef>;
  prefs: VoicePrefs;
  settingsOpen: boolean;
};

type VoiceActions = {
  set: (patch: Partial<VoiceData>) => void;
  applyRoster: (channelIds: string[], items: { channel_id: string; participants: VoiceParticipantWire[] }[]) => void;
  applyRosterEvent: (channelId: string, p: VoiceParticipantWire) => void;
  mergeProfiles: (p: Record<string, ProfileRef> | undefined) => void;
  setSpeaking: (ids: string[]) => void;
};

export const useVoiceStore = create<VoiceData & VoiceActions>((set) => ({
  status: "idle",
  target: null,
  joiningChannelId: null,
  selfId: null,
  canSpeak: true,
  selfMute: false,
  selfDeaf: false,
  serverMute: false,
  serverDeaf: false,
  pttHeld: false,
  pttBlurred: false,
  micUnavailable: null,
  cameraOn: false,
  screenOn: false,
  videoPending: null,
  videoVersion: 0,
  watching: null,
  lastFailure: null,
  needsAudioUnlock: false,
  quality: "unknown",
  speaking: {},
  rosters: {},
  roomSince: {},
  profiles: {},
  prefs: DEFAULT_PREFS,
  settingsOpen: false,
  set: (patch) => set(patch),
  applyRoster: (channelIds, items) =>
    set((s) => {
      const roomSince = { ...s.roomSince };
      for (const id of channelIds) delete roomSince[id];
      for (const it of items) {
        const since = it.participants.find((p) => p.room_active_since)?.room_active_since;
        if (since) roomSince[it.channel_id] = since;
      }
      return { rosters: applySnapshot(s.rosters, channelIds, items), roomSince };
    }),
  applyRosterEvent: (channelId, p) =>
    set((s) => {
      const next = applyEvent(s.rosters, channelId, p);
      const since = p.room_active_since;
      const active = p.state === "CONNECTED" || p.state === "CONNECTING";
      const sinceChanged = active && since && s.roomSince[channelId] !== since;
      if (next === s.rosters && !sinceChanged) return s;
      return {
        rosters: next,
        roomSince: sinceChanged ? { ...s.roomSince, [channelId]: since } : s.roomSince,
      };
    }),
  mergeProfiles: (p) => {
    if (!p || Object.keys(p).length === 0) return;
    set((s) => ({ profiles: { ...s.profiles, ...p } }));
  },
  setSpeaking: (ids) =>
    set((s) => {
      const prev = Object.keys(s.speaking);
      if (prev.length === ids.length && ids.every((id) => s.speaking[id])) return s;
      const speaking: Record<string, true> = {};
      for (const id of ids) speaking[id] = true;
      return { speaking };
    }),
}));
