"use client";

import type { Participant, RemoteTrack, Room } from "livekit-client";
import { toast } from "sonner";

import { tNow } from "@/i18n/now";
import { BffError, bffFetch } from "@/lib/bff/client";
import type { ProfileRef } from "@/lib/community/mappers";
import { loadPrefs, savePrefs, type VoicePrefs } from "@/lib/voice/prefs";
import { userIdFromIdentity, type VoiceParticipantWire } from "@/lib/voice/roster";
import { playCue, type Cue } from "@/lib/voice/sounds";
import { useVoiceStore, type VoiceTarget } from "@/stores/voice-store";

/**
 * The tab's one voice connection (GL-ADR-032). It lives at module scope,
 * outside React, so navigating between pages never tears the call down; the
 * provider and the UI only call these functions and read `useVoiceStore`.
 * livekit-client is loaded on the first join, so pages that never join a
 * voice channel do not pay for it.
 */

type JoinResponse = {
  channel_id: string;
  url: string;
  token: string;
  can_speak: boolean;
  user_limit: number;
  me: VoiceParticipantWire;
  roster: VoiceParticipantWire[];
  profiles?: Record<string, ProfileRef>;
};

const GW = "/api/gw/media/v1/voice";

let room: Room | null = null;
/** Bumped by every join/leave: a late result of an older attempt is dropped. */
let attempt = 0;
/** Set while we disconnect on purpose, so the Disconnected handler stays quiet. */
let intentional = false;
let autoRejoined = false;
let lastDisplayName = "";
let micChain: Promise<unknown> = Promise.resolve();
let pttTimer: ReturnType<typeof setTimeout> | null = null;
let prefsLoaded = false;

const store = () => useVoiceStore.getState();

function cue(c: Cue) {
  if (store().prefs.sounds) playCue(c);
}

/** Hidden host for remote <audio> elements; outside every React tree. */
function audioHost(): HTMLElement {
  let el = document.getElementById("glitch-voice-audio");
  if (!el) {
    el = document.createElement("div");
    el.id = "glitch-voice-audio";
    el.setAttribute("aria-hidden", "true");
    el.style.display = "none";
    document.body.appendChild(el);
  }
  return el;
}

export function ensurePrefs(): VoicePrefs {
  if (!prefsLoaded && typeof window !== "undefined") {
    prefsLoaded = true;
    store().set({ prefs: loadPrefs() });
  }
  return store().prefs;
}

function deafened(): boolean {
  const s = store();
  return s.selfDeaf || s.serverDeaf;
}

function applyDeafen() {
  const deaf = deafened();
  audioHost()
    .querySelectorAll("audio")
    .forEach((a) => {
      a.muted = deaf;
    });
}

/** Whether the microphone should be sending right now. */
function micWanted(): boolean {
  const s = store();
  if (!s.canSpeak || s.serverMute || s.selfMute || s.selfDeaf || s.micUnavailable) return false;
  return s.prefs.inputMode === "vad" || s.pttHeld;
}

function captureOptions() {
  const p = store().prefs;
  return {
    echoCancellation: p.echoCancellation,
    noiseSuppression: p.noiseSuppression,
    autoGainControl: p.autoGainControl,
    deviceId: p.inputDeviceId ?? undefined,
  };
}

/** Serialised so a fast PTT tap never leaves the mic in the wrong state. */
function applyMic(): Promise<unknown> {
  micChain = micChain
    .then(async () => {
      const r = room;
      if (!r || r.state !== "connected") return;
      const want = micWanted();
      const pub = r.localParticipant.getTrackPublication("microphone" as never);
      const sending = Boolean(pub && !pub.isMuted);
      if (want === sending) return;
      await r.localParticipant.setMicrophoneEnabled(want, captureOptions());
    })
    .catch((err: unknown) => micFailed(err));
  return micChain;
}

function micFailed(err: unknown) {
  const name = err instanceof Error ? err.name : "";
  const kind = name === "NotFoundError" || name === "OverconstrainedError" ? "none" : "denied";
  if (store().micUnavailable === kind) return;
  store().set({ micUnavailable: kind });
  toast.warning(tNow(kind === "none" ? "voice.notice.NO_MIC" : "voice.notice.MIC_DENIED"));
}

function errorCode(err: unknown): string {
  if (err instanceof BffError) {
    if (err.code === "ROOM_FULL" || err.code === "VOICE_FORBIDDEN") return err.code;
    if (err.status === 403 || err.status === 404) return "VOICE_FORBIDDEN";
    if (err.status >= 500) return "UNAVAILABLE";
  }
  return "FAILED";
}

function resetCallState(keepTarget = false) {
  store().set({
    status: "idle",
    joiningChannelId: null,
    target: keepTarget ? store().target : null,
    pttHeld: false,
    needsAudioUnlock: false,
    quality: "unknown",
    speaking: {},
    serverMute: false,
    serverDeaf: false,
  });
}

function removeSelfFromRoster(channelId: string | undefined) {
  const s = store();
  if (!channelId || !s.selfId) return;
  s.applyRosterEvent(channelId, {
    user_id: s.selfId,
    state: "LEFT",
    can_speak: false,
    self_mute: false,
    self_deaf: false,
    server_mute: false,
    server_deaf: false,
    fence: s.rosters[channelId]?.[s.selfId]?.fence ?? 0,
  });
}

async function teardown(): Promise<void> {
  const r = room;
  room = null;
  if (!r) return;
  intentional = true;
  try {
    await r.disconnect();
  } catch {
    /* already gone */
  } finally {
    intentional = false;
  }
  audioHost().replaceChildren();
}

function wireRoom(r: Room, lk: typeof import("livekit-client"), target: VoiceTarget) {
  const { RoomEvent, Track, DisconnectReason } = lk;

  r.on(RoomEvent.TrackSubscribed, (track: RemoteTrack) => {
    if (track.kind !== Track.Kind.Audio) return;
    const el = track.attach() as HTMLAudioElement;
    el.muted = deafened();
    audioHost().appendChild(el);
  });
  r.on(RoomEvent.TrackUnsubscribed, (track: RemoteTrack) => {
    track.detach().forEach((el) => el.remove());
  });
  r.on(RoomEvent.ActiveSpeakersChanged, (speakers: Participant[]) => {
    const ids: string[] = [];
    for (const p of speakers) {
      const id = userIdFromIdentity(p.identity);
      if (id) ids.push(id);
    }
    store().setSpeaking(ids);
  });
  r.on(RoomEvent.ConnectionQualityChanged, (quality: string, p: Participant) => {
    if (p.identity !== r.localParticipant.identity) return;
    store().set({ quality: quality as never });
  });
  r.on(RoomEvent.AudioPlaybackStatusChanged, () => {
    store().set({ needsAudioUnlock: !r.canPlaybackAudio });
  });
  r.on(RoomEvent.ParticipantConnected, () => cue("peer-join"));
  r.on(RoomEvent.ParticipantDisconnected, () => cue("peer-leave"));
  r.on(RoomEvent.ParticipantPermissionsChanged, (_prev: unknown, p: Participant) => {
    if (p.identity !== r.localParticipant.identity) return;
    const canSpeak = Boolean(r.localParticipant.permissions?.canPublish);
    store().set({ canSpeak });
    void applyMic();
  });
  r.on(RoomEvent.MediaDevicesError, (err: Error) => micFailed(err));
  r.on(RoomEvent.Reconnecting, () => store().set({ status: "reconnecting" }));
  r.on(RoomEvent.Reconnected, () => store().set({ status: "connected" }));
  r.on(RoomEvent.Disconnected, (reason?: number) => {
    if (intentional || room !== r) return;
    room = null;
    audioHost().replaceChildren();
    removeSelfFromRoster(target.channelId);
    cue("leave");
    const removed =
      reason === DisconnectReason.PARTICIPANT_REMOVED ||
      reason === DisconnectReason.DUPLICATE_IDENTITY ||
      reason === DisconnectReason.ROOM_DELETED;
    resetCallState();
    if (removed) {
      toast.info(tNow("voice.notice.REMOVED"));
      return;
    }
    // A network drop that LiveKit could not resume: one fresh admission.
    if (!autoRejoined) {
      autoRejoined = true;
      void joinVoice(target, lastDisplayName);
      return;
    }
    toast.error(tNow("voice.notice.CONNECTION_LOST"));
  });
}

/**
 * Join (or switch to) a voice channel. Media Control admits the user and
 * revokes any previous connection (switching rooms ends the old one on the
 * server); the old Room here is closed before the new one connects.
 */
export async function joinVoice(target: VoiceTarget, displayName: string): Promise<boolean> {
  ensurePrefs();
  const s = store();
  if (s.target?.channelId === target.channelId && (s.status === "connected" || s.status === "connecting")) return true;
  if (s.joiningChannelId === target.channelId) return false;
  const my = ++attempt;
  lastDisplayName = displayName;
  const prevChannel = s.target?.channelId;
  s.set({ joiningChannelId: target.channelId, status: s.status === "idle" ? "joining" : s.status });

  // Start loading the SDK while Media admits us.
  const lkP = import("livekit-client");
  let res: JoinResponse;
  try {
    res = await bffFetch<JoinResponse>(`/api/bff/voice/join/${target.channelId}`, {
      method: "POST",
      body: { idempotency_key: crypto.randomUUID(), display_name: displayName },
    });
  } catch (err) {
    if (my !== attempt) return false;
    store().set({ joiningChannelId: null, status: room ? store().status : "idle" });
    const code = errorCode(err);
    toast.error(tNow(`voice.notice.${code}`));
    return false;
  }
  if (my !== attempt) return false;

  await teardown();
  if (prevChannel && prevChannel !== target.channelId) removeSelfFromRoster(prevChannel);
  const lk = await lkP;
  if (my !== attempt) return false;

  const prefs = store().prefs;
  store().mergeProfiles(res.profiles);
  store().applyRoster([target.channelId], [{ channel_id: target.channelId, participants: res.roster ?? [] }]);
  store().set({
    status: "connecting",
    target,
    selfId: res.me.user_id,
    canSpeak: res.can_speak,
    serverMute: res.me.server_mute,
    serverDeaf: res.me.server_deaf,
    micUnavailable: null,
    pttBlurred: false,
  });

  const r = new lk.Room({
    adaptiveStream: true,
    dynacast: true,
    disconnectOnPageLeave: true,
    audioCaptureDefaults: captureOptions(),
    audioOutput: prefs.outputDeviceId ? { deviceId: prefs.outputDeviceId } : undefined,
    publishDefaults: { dtx: true, red: true, audioPreset: lk.AudioPresets.music },
  });
  room = r;
  if (process.env.NODE_ENV !== "production") {
    // Dev/E2E inspection only (getStats, participant state); never in a build.
    (window as unknown as { __glitchVoiceRoom?: Room }).__glitchVoiceRoom = r;
  }
  wireRoom(r, lk, target);
  try {
    await r.connect(res.url, res.token, { autoSubscribe: true });
  } catch {
    if (my !== attempt) return false;
    room = null;
    removeSelfFromRoster(target.channelId);
    resetCallState();
    toast.error(tNow("voice.notice.UNAVAILABLE"));
    return false;
  }
  if (my !== attempt || room !== r) return false;
  autoRejoined = false;
  store().set({ status: "connected", joiningChannelId: null, needsAudioUnlock: !r.canPlaybackAudio });
  cue("join");

  // Open the device once (permission prompt now, instant PTT later), then
  // settle on the wanted state.
  if (res.can_speak && !res.me.server_mute) {
    try {
      await r.localParticipant.setMicrophoneEnabled(true, captureOptions());
    } catch (err) {
      micFailed(err);
    }
  }
  await applyMic();
  applyDeafen();
  const cur = store();
  if (cur.selfMute !== res.me.self_mute || cur.selfDeaf !== res.me.self_deaf) void pushSelfState();
  return true;
}

export async function leaveVoice(): Promise<void> {
  attempt++;
  const channelId = store().target?.channelId;
  const wasIn = Boolean(room);
  await teardown();
  removeSelfFromRoster(channelId);
  resetCallState();
  if (wasIn) cue("leave");
  try {
    await bffFetch(`${GW}/leave`, { method: "POST", body: {} });
  } catch {
    /* the webhook and the reconciler end the participant anyway */
  }
}

/** Best effort on tab close: LiveKit's own leave plus a keepalive request. */
export function leaveOnUnload(): void {
  if (!room) return;
  try {
    void fetch(`${GW}/leave`, {
      method: "POST",
      keepalive: true,
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });
  } catch {
    /* ignore */
  }
}

async function pushSelfState() {
  const s = store();
  try {
    await bffFetch(`${GW}/state`, { method: "POST", body: { self_mute: s.selfMute, self_deaf: s.selfDeaf } });
  } catch {
    /* the local state still applies; the roster catches up on the next change */
  }
}

/** Mute toggle. Un-muting while deafened also un-deafens (as users expect). */
export function toggleMute(): void {
  ensurePrefs();
  const s = store();
  if (s.selfMute || s.selfDeaf) {
    s.set({ selfMute: false, selfDeaf: false });
    cue("unmute");
  } else {
    s.set({ selfMute: true });
    cue("mute");
  }
  void selfChanged();
}

let muteBeforeDeaf = false;

/** Deafen implies mute; un-deafening restores the previous mute. */
export function toggleDeaf(): void {
  ensurePrefs();
  const s = store();
  if (s.selfDeaf) {
    s.set({ selfDeaf: false, selfMute: muteBeforeDeaf });
    cue("unmute");
  } else {
    muteBeforeDeaf = s.selfMute;
    s.set({ selfDeaf: true, selfMute: true });
    cue("mute");
  }
  void selfChanged();
}

async function selfChanged() {
  applyDeafen();
  await applyMic();
  if (room) await pushSelfState();
}

/** Push-to-talk key state (provider forwards key/mouse events). */
export function setPtt(held: boolean): void {
  const s = store();
  if (s.prefs.inputMode !== "ptt" || !room) return;
  if (held) {
    if (pttTimer) {
      clearTimeout(pttTimer);
      pttTimer = null;
    }
    if (s.pttHeld) return;
    s.set({ pttHeld: true });
    if (micWanted()) cue("ptt-on");
    void applyMic();
    return;
  }
  if (!s.pttHeld || pttTimer) return;
  pttTimer = setTimeout(() => {
    pttTimer = null;
    store().set({ pttHeld: false });
    void applyMic();
    if (!store().selfMute) cue("ptt-off");
  }, s.prefs.pttReleaseMs);
}

/** Tab lost focus: PTT cannot read keys, so release at once (never a stuck mic). */
export function setBlurred(blurred: boolean): void {
  const s = store();
  if (blurred && s.pttHeld) {
    if (pttTimer) clearTimeout(pttTimer);
    pttTimer = null;
    s.set({ pttHeld: false });
    void applyMic();
  }
  if (s.pttBlurred !== blurred) s.set({ pttBlurred: blurred });
}

export async function updatePrefs(patch: Partial<VoicePrefs>): Promise<void> {
  const prev = ensurePrefs();
  const next = { ...prev, ...patch };
  savePrefs(next);
  store().set({ prefs: next, pttHeld: false });
  const r = room;
  if (!r) return;
  try {
    if (patch.outputDeviceId !== undefined && next.outputDeviceId) {
      await r.switchActiveDevice("audiooutput", next.outputDeviceId);
    }
    const processing =
      patch.noiseSuppression !== undefined || patch.echoCancellation !== undefined || patch.autoGainControl !== undefined;
    if (patch.inputDeviceId !== undefined && next.inputDeviceId && !processing) {
      await r.switchActiveDevice("audioinput", next.inputDeviceId);
    } else if (processing || patch.inputDeviceId !== undefined) {
      // Constraints change: republish the mic with the new capture options.
      const pub = r.localParticipant.getTrackPublication("microphone" as never);
      if (pub?.track) await r.localParticipant.unpublishTrack(pub.track);
      if (store().canSpeak) {
        await r.localParticipant.setMicrophoneEnabled(true, captureOptions());
      }
    }
  } catch (err) {
    micFailed(err);
  }
  store().set({ micUnavailable: null });
  await applyMic();
}

export async function unlockAudio(): Promise<void> {
  try {
    await room?.startAudio();
  } finally {
    store().set({ needsAudioUnlock: room ? !room.canPlaybackAudio : false });
  }
}

export type ModerationAction = "mute" | "unmute" | "deafen" | "undeafen" | "disconnect";

export async function moderate(channelId: string, userId: string, action: ModerationAction): Promise<void> {
  try {
    await bffFetch(`${GW}/channels/${channelId}/members/${userId}/${action}`, { method: "POST", body: {} });
  } catch (err) {
    toast.error(tNow(`voice.notice.${errorCode(err)}`));
  }
}

/** A realtime `voice.state` event (already folded into the roster by the provider). */
export function onRosterEvent(channelId: string, p: VoiceParticipantWire): void {
  const s = store();
  if (!s.selfId || p.user_id !== s.selfId || s.target?.channelId !== channelId) return;
  // Ending a connection (moderator, lost permission, joined elsewhere) is
  // done by LiveKit RemoveParticipant, which fires Disconnected here; the
  // event only carries the server mute/deafen state.
  if (p.state !== "CONNECTED" && p.state !== "CONNECTING") return;
  const changed = p.server_mute !== s.serverMute || p.server_deaf !== s.serverDeaf || p.can_speak !== s.canSpeak;
  if (!changed) return;
  s.set({ serverMute: p.server_mute, serverDeaf: p.server_deaf, canSpeak: p.can_speak });
  applyDeafen();
  void applyMic();
}

/** Devices for the settings dialog (labels need a granted permission). */
export async function listDevices(): Promise<{ inputs: MediaDeviceInfo[]; outputs: MediaDeviceInfo[] }> {
  const lk = await import("livekit-client");
  const [inputs, outputs] = await Promise.all([
    lk.Room.getLocalDevices("audioinput", false).catch(() => []),
    lk.Room.getLocalDevices("audiooutput", false).catch(() => []),
  ]);
  return { inputs, outputs };
}
