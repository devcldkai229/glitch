/**
 * Voice rosters (GL-ADR-032) as the UI keeps them: per voice channel, who is
 * in the room and their audio state. Pure (node --test): snapshot + realtime
 * `voice.state` deltas fold into the same shape.
 */

export type VoiceParticipantWire = {
  user_id: string;
  state: string; // CONNECTING | CONNECTED | LEFT | EXPIRED | REVOKED
  can_speak: boolean;
  self_mute: boolean;
  self_deaf: boolean;
  server_mute: boolean;
  server_deaf: boolean;
  /** Admission counter of the user (newer connection = higher fence). */
  fence?: number;
  /** Holds a camera / screen-share publish slot (GL-ADR-032 Phase 2). */
  camera?: boolean;
  screen?: boolean;
  /** When the room's current conversation started (call timer). */
  room_active_since?: string;
  joined_at?: string;
};

export type VoiceMember = {
  userId: string;
  connecting: boolean;
  canSpeak: boolean;
  selfMute: boolean;
  selfDeaf: boolean;
  serverMute: boolean;
  serverDeaf: boolean;
  camera: boolean;
  screen: boolean;
  fence: number;
  /** Order of arrival in the room (stable list order). */
  order: number;
};

/** channelId → userId → member. */
export type Rosters = Record<string, Record<string, VoiceMember>>;

const ACTIVE = new Set(["CONNECTING", "CONNECTED"]);

let seq = 0;

export function toMember(w: VoiceParticipantWire, order?: number): VoiceMember {
  return {
    userId: w.user_id,
    connecting: w.state === "CONNECTING",
    canSpeak: w.can_speak,
    selfMute: w.self_mute,
    selfDeaf: w.self_deaf,
    serverMute: w.server_mute,
    serverDeaf: w.server_deaf,
    camera: Boolean(w.camera),
    screen: Boolean(w.screen),
    fence: w.fence ?? 0,
    order: order ?? ++seq,
  };
}

/** Replace the rosters of the given channels with a server snapshot (channels absent = empty room). */
export function applySnapshot(prev: Rosters, channelIds: string[], items: { channel_id: string; participants: VoiceParticipantWire[] }[]): Rosters {
  const next: Rosters = { ...prev };
  for (const id of channelIds) next[id] = {};
  for (const it of items) {
    const room: Record<string, VoiceMember> = {};
    it.participants.forEach((p, i) => {
      if (ACTIVE.has(p.state)) room[p.user_id] = toMember(p, i);
    });
    next[it.channel_id] = room;
  }
  return next;
}

/**
 * Fold one `voice.state` event. A user is in at most one room, so joining a
 * room removes them from every other room of the same community view.
 */
export function applyEvent(prev: Rosters, channelId: string, w: VoiceParticipantWire): Rosters {
  const active = ACTIVE.has(w.state);
  const current = prev[channelId] ?? {};
  const existing = current[w.user_id];
  const next: Rosters = { ...prev };
  if (active) {
    if (existing && (w.fence ?? 0) < existing.fence) return prev;
    for (const [cid, room] of Object.entries(prev)) {
      if (cid !== channelId && room[w.user_id]) {
        const copy = { ...room };
        delete copy[w.user_id];
        next[cid] = copy;
      }
    }
    next[channelId] = { ...current, [w.user_id]: toMember(w, existing?.order) };
    return next;
  }
  if (!existing) return prev;
  // A late "left" of an older connection never removes the newer one.
  if ((w.fence ?? 0) < existing.fence) return prev;
  const copy = { ...current };
  delete copy[w.user_id];
  next[channelId] = copy;
  return next;
}

/** Members of a room in arrival order. */
export function membersOf(rosters: Rosters, channelId: string): VoiceMember[] {
  return Object.values(rosters[channelId] ?? {}).sort((a, b) => a.order - b.order);
}

/** LiveKit identity `u:{userId}:f:{fence}` → userId (null when foreign). */
export function userIdFromIdentity(identity: string): string | null {
  const m = /^u:([0-9a-f-]{36}):f:\d+$/i.exec(identity);
  return m ? m[1] : null;
}

/** Effective "cannot be heard" for a member (self or server). */
export function isMuted(m: Pick<VoiceMember, "selfMute" | "serverMute" | "canSpeak">): boolean {
  return m.selfMute || m.serverMute || !m.canSpeak;
}

/** Push-to-talk key label for settings ("V", "Space", "Mouse 4"…). */
export function keyLabel(code: string): string {
  if (code.startsWith("Key")) return code.slice(3);
  if (code.startsWith("Digit")) return code.slice(5);
  if (code === "Space") return "Space";
  if (code.startsWith("Mouse")) return code.replace("Mouse", "Mouse ");
  return code;
}

/** Call timer text: "0:07", "12:34", "1:02:03". */
export function formatElapsed(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const sec = total % 60;
  const ss = String(sec).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${ss}` : `${m}:${ss}`;
}
