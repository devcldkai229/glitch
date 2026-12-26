"use client";

import type {
  LocalTrack,
  LocalTrackPublication,
  Participant,
  RemoteParticipant,
  RemoteTrack,
  RemoteTrackPublication,
  Room,
  Track,
  TrackPublication,
} from "livekit-client";
import { toast } from "sonner";

import { tNow } from "@/i18n/now";
import { BffError, bffFetch } from "@/lib/bff/client";
import { onVoiceJoined } from "@/lib/cosmetics/triggers";
import type { ProfileRef } from "@/lib/community/mappers";
import { attachLevel, detachAllLevels, detachLevel, isMeasured, onSpeakingChange, resumeLevels } from "@/lib/voice/audio-levels";
import { clearLeft, markLeft } from "@/lib/voice/left-marker";
import { classifyMediaError, isMissingSavedDevice } from "@/lib/voice/media-errors";
import { loadPrefs, savePrefs, type VoicePrefs } from "@/lib/voice/prefs";
import { userIdFromIdentity, type VoiceParticipantWire } from "@/lib/voice/roster";
import { playCue, type Cue } from "@/lib/voice/sounds";
import { startQualityReporting } from "@/lib/rtc/quality";
import { useVoiceStore, type VoiceTarget } from "@/stores/voice-store";

/**
 * The tab's one voice connection (GL-ADR-032). It lives at module scope,
 * outside React, so navigating between pages never tears the call down; the
 * provider and the UI only call these functions and read `useVoiceStore`.
 * livekit-client is loaded on the first join, so pages that never join a
 * voice channel do not pay for it.
 *
 * Phase 2 adds camera and screen share. The server grants each video source
 * (publish slot → LiveKit canPublishSources) before the browser publishes;
 * remote screen shares are only subscribed while this tab watches them.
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

export type SelfInfo = { id: string; displayName: string; handle?: string; avatarSeed?: string | null };
export type VideoSource = "camera" | "screen";

/** One video track known to this tab (local or remote). */
export type VideoEntry = {
  userId: string;
  source: VideoSource;
  track: Track;
  local: boolean;
};

const GW = "/api/gw/media/v1/voice";
/** LiveKit TrackSource enum values carried in participant permissions. */
const PROTO_SOURCE = { camera: 1, microphone: 2, screen_share: 3, screen_share_audio: 4 } as const;
const CONNECT_TIMEOUT_MS = 15_000;

let lk: typeof import("livekit-client") | null = null;
let room: Room | null = null;
/** Bumped by every join/leave: a late result of an older attempt is dropped. */
let attempt = 0;
/** Set while we disconnect on purpose, so the Disconnected handler stays quiet. */
let intentional = false;
let autoRejoined = false;
let lastTarget: VoiceTarget | null = null;
let lastSelf: SelfInfo | null = null;
let micChain: Promise<unknown> = Promise.resolve();
let pttTimer: ReturnType<typeof setTimeout> | null = null;
let prefsLoaded = false;
let muteBeforeDeaf = false;
/** The page is unloading (reload / close): the SDK's own disconnect is expected. */
let unloading = false;
/** Leaving on purpose: a reload during the disconnect must not bring the call back. */
let leaving = false;
/** When this tab last left on purpose (ms). */
let leftAt = 0;

/** userId → source → track. Module scope: Track objects never go into React state. */
const videos = new Map<string, Partial<Record<VideoSource, VideoEntry>>>();
/** Local screen-share tracks (video + optional audio) for one share instance. */
let localScreen: LocalTrack[] = [];

const store = () => useVoiceStore.getState();

// --- resume after a page reload -------------------------------------------------
// A reload tears down every WebRTC connection; the call comes back by joining
// again. sessionStorage is per tab and survives F5, so only this tab resumes,
// and only shortly after it was unloaded (not hours later in a restored tab).
const RESUME_KEY = "glitch.voice.resume.v1";
const RESUME_WINDOW_MS = 30_000;

function saveResume(target: VoiceTarget) {
  try {
    window.sessionStorage.setItem(RESUME_KEY, JSON.stringify({ target, at: Date.now() }));
  } catch {
    /* no resume without storage */
  }
}

export function clearResume(): void {
  try {
    window.sessionStorage.removeItem(RESUME_KEY);
  } catch {
    /* ignore */
  }
}

/** The call this tab was in right before a reload (null when none or too old). */
export function readResume(): VoiceTarget | null {
  try {
    const raw = window.sessionStorage.getItem(RESUME_KEY);
    if (!raw) return null;
    const v = JSON.parse(raw) as { target?: VoiceTarget; at?: number };
    const t = v.target;
    if (!t || typeof t.channelId !== "string" || typeof v.at !== "number" || Date.now() - v.at > RESUME_WINDOW_MS) {
      clearResume();
      return null;
    }
    return t;
  } catch {
    return null;
  }
}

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

function savePrefPatch(patch: Partial<VoicePrefs>) {
  const next = { ...store().prefs, ...patch };
  savePrefs(next);
  store().set({ prefs: next });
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

// --- video registry -------------------------------------------------------

function bumpVideo() {
  store().set({ videoVersion: store().videoVersion + 1 });
}

function setVideo(userId: string, source: VideoSource, entry: VideoEntry | null) {
  const cur = { ...(videos.get(userId) ?? {}) };
  if (entry) cur[source] = entry;
  else delete cur[source];
  if (Object.keys(cur).length === 0) videos.delete(userId);
  else videos.set(userId, cur);
  bumpVideo();
}

/** The video track of one person and source (null when none). Read with `videoVersion`. */
export function getVideo(userId: string, source: VideoSource): VideoEntry | null {
  return videos.get(userId)?.[source] ?? null;
}

/** Every video entry this tab has (stage tiles). */
export function allVideos(): VideoEntry[] {
  const out: VideoEntry[] = [];
  for (const v of videos.values()) {
    if (v.screen) out.push(v.screen);
    if (v.camera) out.push(v.camera);
  }
  return out;
}

function clearVideo() {
  videos.clear();
  localScreen = [];
  store().set({ cameraOn: false, screenOn: false, videoPending: null, watching: null });
  bumpVideo();
}

function sourceOf(pub: TrackPublication): VideoSource | "mic" | "screenAudio" | null {
  switch (pub.source) {
    case "camera":
      return "camera";
    case "screen_share":
      return "screen";
    case "screen_share_audio":
      return "screenAudio";
    case "microphone":
      return "mic";
  }
  return null;
}

// --- subscriptions ----------------------------------------------------------

/**
 * Subscription policy (autoSubscribe is off): microphones and cameras of
 * everyone, screen video + audio only for the share this tab watches. Video
 * tracks are paused by adaptiveStream while no visible element shows them.
 */
function wantSubscribed(pub: RemoteTrackPublication, p: RemoteParticipant): boolean {
  const kind = sourceOf(pub);
  if (kind === "mic" || kind === "camera") return true;
  if (kind === "screen" || kind === "screenAudio") {
    const uid = userIdFromIdentity(p.identity);
    return Boolean(uid) && store().watching === uid;
  }
  return false;
}

function applySubscriptions() {
  const r = room;
  if (!r) return;
  if (r.localParticipant.permissions && r.localParticipant.permissions.canSubscribe === false) return;
  for (const p of r.remoteParticipants.values()) {
    for (const pub of p.trackPublications.values()) {
      const want = wantSubscribed(pub, p);
      if (pub.isSubscribed !== want || (want && !pub.isDesired)) pub.setSubscribed(want);
    }
  }
}

/** Watch (or stop watching) one person's screen share. */
export function watchScreen(userId: string | null): void {
  if (store().watching === userId) return;
  store().set({ watching: userId });
  applySubscriptions();
}

// --- microphone -------------------------------------------------------------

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
  const kind = classifyMediaError(err, "mic");
  const unavailable = kind === "cancelled" ? "unknown" : kind;
  if (store().micUnavailable === unavailable) return;
  store().set({ micUnavailable: unavailable });
  toast.warning(tNow(`voice.mic.${unavailable}`));
}

/**
 * Opens the microphone once (permission prompt; instant PTT later). A saved
 * input device that disappeared falls back to the system default.
 */
async function openMic(r: Room): Promise<void> {
  try {
    await r.localParticipant.setMicrophoneEnabled(true, captureOptions());
    measureSelf(r);
  } catch (err) {
    if (isMissingSavedDevice(err) && store().prefs.inputDeviceId) {
      savePrefPatch({ inputDeviceId: null });
      try {
        await r.localParticipant.setMicrophoneEnabled(true, captureOptions());
        return;
      } catch (again) {
        micFailed(again);
        return;
      }
    }
    micFailed(err);
  }
}

/** Re-attach the own level meter (the mic track changes on a device switch). */
function measureSelf(r: Room) {
  const uid = store().selfId;
  const pub = r.localParticipant.getTrackPublication("microphone" as never);
  if (uid) attachLevel(uid, pub?.track?.mediaStreamTrack);
}

/** "Try again" after the mic was blocked/busy (the user fixed the browser or closed the other app). */
export async function retryMic(): Promise<void> {
  const r = room;
  store().set({ micUnavailable: null });
  if (!r || !store().canSpeak) return;
  await openMic(r);
  await applyMic();
}

// --- errors -----------------------------------------------------------------

function errorCode(err: unknown): string {
  if (err instanceof BffError) {
    if (["ROOM_FULL", "VOICE_FORBIDDEN", "VIDEO_FORBIDDEN", "SOURCE_FULL", "NOT_CONNECTED"].includes(err.code)) return err.code;
    if (err.status === 403 || err.status === 404) return "VOICE_FORBIDDEN";
    if (err.status >= 500) return "UNAVAILABLE";
  }
  return "FAILED";
}

function retryable(err: unknown): boolean {
  return err instanceof BffError && (err.status === 502 || err.status === 503 || err.status === 504);
}

function resetCallState() {
  store().set({
    status: "idle",
    joiningChannelId: null,
    target: null,
    pttHeld: false,
    needsAudioUnlock: false,
    quality: "unknown",
    speaking: {},
    serverMute: false,
    serverDeaf: false,
  });
  clearVideo();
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
  detachAllLevels();
}

function canSpeakFrom(r: Room): boolean {
  const perm = r.localParticipant.permissions;
  if (!perm) return store().canSpeak;
  return Boolean(perm.canPublish) && (perm.canPublishSources ?? []).includes(PROTO_SOURCE.microphone as never);
}

// --- room wiring ------------------------------------------------------------

function wireRoom(r: Room, mod: typeof import("livekit-client"), target: VoiceTarget) {
  const { RoomEvent, Track: T, DisconnectReason } = mod;

  r.on(RoomEvent.TrackPublished, () => applySubscriptions());
  r.on(RoomEvent.ParticipantConnected, () => applySubscriptions());
  r.on(RoomEvent.TrackSubscribed, (track: RemoteTrack, pub: RemoteTrackPublication, p: RemoteParticipant) => {
    const uid = userIdFromIdentity(p.identity);
    const src = sourceOf(pub);
    if (track.kind === T.Kind.Audio) {
      const el = track.attach() as HTMLAudioElement;
      el.muted = deafened();
      audioHost().appendChild(el);
      if (uid && src === "mic") attachLevel(uid, track.mediaStreamTrack);
      return;
    }
    if (uid && (src === "camera" || src === "screen")) setVideo(uid, src, { userId: uid, source: src, track, local: false });
  });
  r.on(RoomEvent.TrackUnsubscribed, (track: RemoteTrack, pub: RemoteTrackPublication, p: RemoteParticipant) => {
    track.detach().forEach((el) => {
      if (el.parentElement === audioHost()) el.remove();
    });
    const uid = userIdFromIdentity(p.identity);
    const src = sourceOf(pub);
    if (uid && src === "mic") detachLevel(uid);
    if (uid && (src === "camera" || src === "screen") && getVideo(uid, src)?.track === track) setVideo(uid, src, null);
  });
  r.on(RoomEvent.TrackUnpublished, (pub: RemoteTrackPublication, p: RemoteParticipant) => {
    const uid = userIdFromIdentity(p.identity);
    const src = sourceOf(pub);
    if (uid && (src === "camera" || src === "screen")) setVideo(uid, src, null);
    if (uid && src === "screen" && store().watching === uid) store().set({ watching: null });
  });
  r.on(RoomEvent.LocalTrackPublished, (pub: LocalTrackPublication) => {
    const uid = store().selfId;
    const src = sourceOf(pub);
    if (uid && src === "mic") attachLevel(uid, pub.track?.mediaStreamTrack);
    if (!uid || !pub.track || (src !== "camera" && src !== "screen")) return;
    setVideo(uid, src, { userId: uid, source: src, track: pub.track, local: true });
    store().set(src === "camera" ? { cameraOn: true } : { screenOn: true });
  });
  r.on(RoomEvent.LocalTrackUnpublished, (pub: LocalTrackPublication) => {
    const uid = store().selfId;
    const src = sourceOf(pub);
    if (!uid || (src !== "camera" && src !== "screen")) return;
    setVideo(uid, src, null);
    store().set(src === "camera" ? { cameraOn: false } : { screenOn: false });
  });
  // "Speaking" comes from the local level meters (audio-levels): instant and
  // in step with the wave bars. The SFU's active speakers are the fallback
  // for anyone this tab cannot measure.
  onSpeakingChange((ids) => store().setSpeaking(ids));
  r.on(RoomEvent.ActiveSpeakersChanged, (speakers: Participant[]) => {
    const ids: string[] = [];
    for (const p of speakers) {
      const id = userIdFromIdentity(p.identity);
      if (id && !isMeasured(id)) ids.push(id);
    }
    const local = Object.keys(store().speaking).filter(isMeasured);
    store().setSpeaking([...new Set([...local, ...ids])]);
  });
  r.on(RoomEvent.ConnectionQualityChanged, (quality: string, p: Participant) => {
    if (p.identity !== r.localParticipant.identity) return;
    store().set({ quality: quality as never });
  });
  r.on(RoomEvent.AudioPlaybackStatusChanged, () => {
    store().set({ needsAudioUnlock: !r.canPlaybackAudio });
  });
  r.on(RoomEvent.ParticipantPermissionsChanged, (_prev: unknown, p: Participant) => {
    if (p.identity !== r.localParticipant.identity) return;
    store().set({ canSpeak: canSpeakFrom(r) });
    // Undeafened by a moderator: subscribe again to what we should hear.
    applySubscriptions();
    void applyMic();
  });
  r.on(RoomEvent.MediaDevicesError, (err: Error) => micFailed(err));
  r.on(RoomEvent.Reconnecting, () => store().set({ status: "reconnecting" }));
  r.on(RoomEvent.Reconnected, () => {
    store().set({ status: "connected" });
    applySubscriptions();
  });
  r.on(RoomEvent.Disconnected, (reason?: number) => {
    if (intentional || room !== r) return;
    if (unloading) {
      // Reload / tab close: never rejoin from a dying page (the request would
      // be cancelled); the next page resumes from sessionStorage instead.
      room = null;
      return;
    }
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
      clearResume();
      toast.info(tNow("voice.notice.REMOVED"));
      return;
    }
    // A network drop that LiveKit could not resume: one fresh admission.
    if (!autoRejoined && lastSelf) {
      autoRejoined = true;
      void joinVoice(target, lastSelf);
      return;
    }
    store().set({ lastFailure: "RTC_UNREACHABLE" });
    toast.error(tNow("voice.notice.CONNECTION_LOST"));
  });
}

/** A saved speaker that is gone would make every remote track silent. */
async function validOutputDevice(): Promise<string | undefined> {
  const id = store().prefs.outputDeviceId;
  if (!id) return undefined;
  try {
    const devices = await navigator.mediaDevices.enumerateDevices();
    if (devices.some((d) => d.kind === "audiooutput" && d.deviceId === id)) return id;
  } catch {
    return undefined;
  }
  savePrefPatch({ outputDeviceId: null });
  return undefined;
}

async function joinRequest(channelId: string, key: string, name: string): Promise<JoinResponse> {
  const call = () =>
    bffFetch<JoinResponse>(`/api/bff/voice/join/${channelId}`, {
      method: "POST",
      body: { idempotency_key: key, display_name: name },
    });
  try {
    return await call();
  } catch (err) {
    if (!retryable(err)) throw err;
    // One retry with the same idempotency key: a join that did commit is replayed.
    await new Promise((r) => setTimeout(r, 600));
    return call();
  }
}

/**
 * Join (or switch to) a voice channel. Media Control admits the user and
 * revokes any previous connection (switching rooms ends the old one on the
 * server); the old Room here is closed before the new one connects. Every
 * exit path leaves the store in a consistent state (never stuck "joining").
 */
export async function joinVoice(target: VoiceTarget, self: SelfInfo): Promise<boolean> {
  ensurePrefs();
  const s = store();
  if (s.target?.channelId === target.channelId && (s.status === "connected" || s.status === "connecting")) return true;
  if (s.joiningChannelId === target.channelId) return false;
  const my = ++attempt;
  lastTarget = target;
  lastSelf = self;
  const prevChannel = s.target?.channelId;
  s.set({ joiningChannelId: target.channelId, status: s.status === "idle" ? "joining" : s.status, lastFailure: null });
  // Our own profile is known: the roster never needs a refetch for us.
  s.mergeProfiles({ [self.id]: { displayName: self.displayName, handle: self.handle ?? "", avatarSeed: self.avatarSeed ?? null } });
  let ok = false;
  try {
    const lkP = import("livekit-client"); // download while Media admits us
    let res: JoinResponse;
    try {
      res = await joinRequest(target.channelId, crypto.randomUUID(), self.displayName);
    } catch (err) {
      if (my !== attempt) return false;
      const code = errorCode(err);
      // Forget the resume only on a definite "no" from the server, not on a
      // network error (offline, cancelled during a reload).
      if (err instanceof BffError && err.status >= 400 && err.status < 500) clearResume();
      if (code === "UNAVAILABLE") store().set({ lastFailure: "UNAVAILABLE" });
      toast.error(tNow(`voice.notice.${code}`));
      return false;
    }
    if (my !== attempt) return false;

    await teardown();
    clearVideo();
    if (prevChannel && prevChannel !== target.channelId) removeSelfFromRoster(prevChannel);
    let mod: typeof import("livekit-client");
    try {
      mod = await lkP;
    } catch {
      // A failed chunk download (offline, deploy in between): undo the admission.
      void bffFetch(`${GW}/leave`, { method: "POST", body: {} }).catch(() => {});
      toast.error(tNow("voice.notice.FAILED"));
      return false;
    }
    lk = mod;
    if (my !== attempt) return false;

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

    const output = await validOutputDevice();
    const r = new mod.Room({
      adaptiveStream: true,
      dynacast: true,
      disconnectOnPageLeave: true,
      audioCaptureDefaults: captureOptions(),
      audioOutput: output ? { deviceId: output } : undefined,
      publishDefaults: { dtx: true, red: true, audioPreset: mod.AudioPresets.music },
    });
    room = r;
    if (process.env.NODE_ENV !== "production") {
      // Dev/E2E inspection only (getStats, participant state); never in a build.
      (window as unknown as { __glitchVoiceRoom?: Room }).__glitchVoiceRoom = r;
    }
    wireRoom(r, mod, target);
    try {
      await r.connect(res.url, res.token, {
        autoSubscribe: false,
        peerConnectionTimeout: CONNECT_TIMEOUT_MS,
        websocketTimeout: CONNECT_TIMEOUT_MS,
      });
    } catch {
      if (my !== attempt) return false;
      if (room === r) room = null;
      intentional = true;
      await r.disconnect().catch(() => {});
      intentional = false;
      removeSelfFromRoster(target.channelId);
      void bffFetch(`${GW}/leave`, { method: "POST", body: {} }).catch(() => {});
      store().set({ lastFailure: "RTC_UNREACHABLE" });
      toast.error(tNow("voice.notice.RTC_UNREACHABLE"));
      return false;
    }
    // Client-side quality (GL-ADR-061): stops with the room.
    r.once(mod.RoomEvent.Disconnected, startQualityReporting(r, "voice"));
    if (my !== attempt || room !== r) return false;
    autoRejoined = false;
    clearLeft();
    saveResume(target);
    store().set({ status: "connected", needsAudioUnlock: !r.canPlaybackAudio });
    cue("join");
    // Entrance effect for the room (GL-ADR-036). The server confirms the
    // admission and dedups; a reload that resumes the call does not replay
    // (once per channel per tab session, plus the server cooldown).
    onVoiceJoined(target.channelId);
    applySubscriptions();

    if (res.can_speak && !res.me.server_mute) await openMic(r);
    await applyMic();
    applyDeafen();
    const cur = store();
    if (cur.selfMute !== res.me.self_mute || cur.selfDeaf !== res.me.self_deaf) void pushSelfState();
    ok = true;
    return true;
  } finally {
    if (my === attempt) {
      const st = store();
      st.set({ joiningChannelId: null });
      if (!ok && !room && st.status !== "idle") resetCallState();
    }
  }
}

/** Dock "Try again" after a failed connection. */
export function retryJoin(): void {
  if (lastTarget && lastSelf) void joinVoice(lastTarget, lastSelf);
}

/** The Join button takes the place of the hang-up button: a double click must not join again. */
export function justLeft(): boolean {
  return Date.now() - leftAt < 800;
}

export async function leaveVoice(): Promise<void> {
  attempt++;
  leaving = true;
  leftAt = Date.now();
  clearResume();
  const channelId = store().target?.channelId;
  if (channelId) markLeft(channelId);
  const wasIn = Boolean(room);
  try {
    await teardown();
  } finally {
    leaving = false;
  }
  removeSelfFromRoster(channelId);
  resetCallState();
  store().set({ lastFailure: null });
  if (wasIn) cue("leave");
  try {
    await bffFetch(`${GW}/leave`, { method: "POST", body: {} });
  } catch {
    /* the webhook and the reconciler end the participant anyway */
  }
}

/** Best effort on tab close: LiveKit's own leave plus a keepalive request. */
/** Called first on pagehide/beforeunload (capture phase, before the SDK's own handler). */
export function markUnloading(): void {
  if (unloading) return;
  unloading = true;
  const s = store();
  // A reload within RESUME_WINDOW_MS joins again.
  if (!leaving && s.target && (s.status === "connected" || s.status === "reconnecting" || s.status === "connecting")) saveResume(s.target);
}

export function leaveOnUnload(): void {
  markUnloading();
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
  } else {
    s.set({ selfMute: true });
  }
  void selfChanged();
}

/** Deafen implies mute; un-deafening restores the previous mute. */
export function toggleDeaf(): void {
  ensurePrefs();
  const s = store();
  if (s.selfDeaf) {
    s.set({ selfDeaf: false, selfMute: muteBeforeDeaf });
  } else {
    muteBeforeDeaf = s.selfMute;
    s.set({ selfDeaf: true, selfMute: true });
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
    void applyMic();
    return;
  }
  if (!s.pttHeld || pttTimer) return;
  pttTimer = setTimeout(() => {
    pttTimer = null;
    store().set({ pttHeld: false });
    void applyMic();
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
  ensurePrefs();
  savePrefPatch(patch);
  store().set({ pttHeld: false });
  const r = room;
  if (!r) return;
  const next = store().prefs;
  try {
    if (patch.outputDeviceId !== undefined && next.outputDeviceId) {
      await r.switchActiveDevice("audiooutput", next.outputDeviceId);
    }
    if (patch.cameraDeviceId !== undefined && next.cameraDeviceId && store().cameraOn) {
      await r.switchActiveDevice("videoinput", next.cameraDeviceId);
    }
    const processing =
      patch.noiseSuppression !== undefined || patch.echoCancellation !== undefined || patch.autoGainControl !== undefined;
    if (patch.inputDeviceId !== undefined && next.inputDeviceId && !processing) {
      await r.switchActiveDevice("audioinput", next.inputDeviceId);
      measureSelf(r);
    } else if (processing || patch.inputDeviceId !== undefined) {
      // Constraints change: republish the mic with the new capture options.
      const pub = r.localParticipant.getTrackPublication("microphone" as never);
      if (pub?.track) await r.localParticipant.unpublishTrack(pub.track);
      if (store().canSpeak) await openMic(r);
    }
  } catch (err) {
    micFailed(err);
  }
  if (patch.inputDeviceId !== undefined || patch.noiseSuppression !== undefined) store().set({ micUnavailable: null });
  await applyMic();
}

export async function unlockAudio(): Promise<void> {
  resumeLevels();
  try {
    await room?.startAudio();
  } finally {
    store().set({ needsAudioUnlock: room ? !room.canPlaybackAudio : false });
  }
}

// --- camera and screen share --------------------------------------------------

async function grant(source: "CAMERA" | "SCREEN"): Promise<void> {
  await bffFetch(`${GW}/publish`, { method: "POST", body: { source } });
}

async function ungrant(source: "CAMERA" | "SCREEN"): Promise<void> {
  try {
    await bffFetch(`${GW}/unpublish`, { method: "POST", body: { source } });
  } catch {
    /* the webhook / reconciler frees the slot anyway */
  }
}

/** The server's grant reaches the SFU first; wait until this client sees it. */
async function waitForSource(r: Room, proto: number, timeoutMs = 4_000): Promise<boolean> {
  const has = () => (r.localParticipant.permissions?.canPublishSources ?? []).includes(proto as never);
  const end = Date.now() + timeoutMs;
  while (!has()) {
    if (Date.now() > end || room !== r) return false;
    await new Promise((res) => setTimeout(res, 50));
  }
  return true;
}

function videoFailed(err: unknown, kind: "camera" | "display") {
  const k = classifyMediaError(err, kind);
  if (k === "cancelled") return;
  if (err instanceof BffError) {
    toast.error(tNow(`voice.notice.${errorCode(err)}`));
    return;
  }
  toast.error(tNow(`voice.${kind === "camera" ? "camera" : "screen"}.${k}`));
}

/**
 * Camera on/off. The capture starts inside the click (user activation, the
 * permission prompt), then the server grants the source, then we publish.
 */
export async function toggleCamera(): Promise<void> {
  const r = room;
  const mod = lk;
  const s = store();
  if (!r || !mod || r.state !== "connected" || s.videoPending) return;
  if (s.cameraOn) {
    const pub = r.localParticipant.getTrackPublication(mod.Track.Source.Camera);
    if (pub?.track) await r.localParticipant.unpublishTrack(pub.track, true);
    store().set({ cameraOn: false });
    await ungrant("CAMERA");
    return;
  }
  store().set({ videoPending: "camera" });
  let track: LocalTrack | null = null;
  try {
    const deviceId = store().prefs.cameraDeviceId ?? undefined;
    try {
      track = await mod.createLocalVideoTrack({ deviceId, resolution: mod.VideoPresets.h720.resolution });
    } catch (err) {
      if (!deviceId || !isMissingSavedDevice(err)) throw err;
      savePrefPatch({ cameraDeviceId: null });
      track = await mod.createLocalVideoTrack({ resolution: mod.VideoPresets.h720.resolution });
    }
    await grant("CAMERA");
    if (!(await waitForSource(r, PROTO_SOURCE.camera))) throw new Error("grant not applied");
    await r.localParticipant.publishTrack(track, {
      source: mod.Track.Source.Camera,
      simulcast: true,
      videoCodec: "vp8",
      videoEncoding: mod.VideoPresets.h720.encoding,
      videoSimulcastLayers: [mod.VideoPresets.h180, mod.VideoPresets.h360],
    });
    store().set({ cameraOn: true });
  } catch (err) {
    (track as LocalTrack | null)?.stop();
    if (!(err instanceof BffError)) await ungrant("CAMERA");
    videoFailed(err, "camera");
  } finally {
    store().set({ videoPending: null });
  }
}

export async function stopScreenShare(): Promise<void> {
  const r = room;
  const tracks = localScreen;
  localScreen = [];
  if (r) {
    for (const t of tracks) {
      await r.localParticipant.unpublishTrack(t, true).catch(() => undefined);
      t.stop();
    }
  }
  store().set({ screenOn: false });
  await ungrant("SCREEN");
}

/**
 * Screen share on/off. getDisplayMedia (the browser's own picker: tab,
 * window or screen, plus tab/system audio where supported) must run first,
 * inside the click; cancelling the picker is silent.
 */
export async function toggleScreenShare(): Promise<void> {
  const r = room;
  const mod = lk;
  const s = store();
  if (!r || !mod || r.state !== "connected" || s.videoPending) return;
  if (s.screenOn) {
    await stopScreenShare();
    return;
  }
  store().set({ videoPending: "screen" });
  const text = s.prefs.screenPreset === "text";
  const preset = text ? mod.ScreenSharePresets.h1080fps15 : mod.ScreenSharePresets.h720fps30;
  let tracks: LocalTrack[] = [];
  try {
    tracks = await r.localParticipant.createScreenTracks({
      audio: s.prefs.screenAudio,
      resolution: preset.resolution,
      contentHint: text ? "detail" : "motion",
      selfBrowserSurface: "exclude",
      surfaceSwitching: "include",
      systemAudio: s.prefs.screenAudio ? "include" : "exclude",
    });
    await grant("SCREEN");
    if (!(await waitForSource(r, PROTO_SOURCE.screen_share))) throw new Error("grant not applied");
    for (const t of tracks) {
      if (t.kind === mod.Track.Kind.Video) {
        await r.localParticipant.publishTrack(t, {
          source: mod.Track.Source.ScreenShare,
          videoCodec: "vp8",
          videoEncoding: preset.encoding,
          simulcast: false,
        });
        // The OS / browser "Stop sharing" button ends the capture.
        t.on(mod.TrackEvent.Ended, () => void stopScreenShare());
      } else {
        await r.localParticipant.publishTrack(t, {
          source: mod.Track.Source.ScreenShareAudio,
          dtx: false,
          red: false,
          audioPreset: mod.AudioPresets.musicHighQuality,
        });
      }
    }
    localScreen = tracks;
    store().set({ screenOn: true });
  } catch (err) {
    for (const t of tracks) {
      await r.localParticipant.unpublishTrack(t, true).catch(() => undefined);
      t.stop();
    }
    if (tracks.length > 0 && !(err instanceof BffError)) await ungrant("SCREEN");
    videoFailed(err, "display");
  } finally {
    store().set({ videoPending: null });
  }
}

export type ModerationAction = "mute" | "unmute" | "deafen" | "undeafen" | "disconnect" | "stop-camera" | "stop-screen";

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
  // event only carries the server mute/deafen/video state.
  if (p.state !== "CONNECTED" && p.state !== "CONNECTING") return;
  // A moderator stopped our camera / screen: the SFU already removed the
  // grant; stop the local capture so the browser indicator goes away.
  if (p.camera === false && s.cameraOn && room && lk) {
    const pub = room.localParticipant.getTrackPublication(lk.Track.Source.Camera);
    if (pub?.track) void room.localParticipant.unpublishTrack(pub.track, true);
    s.set({ cameraOn: false });
  }
  if (p.screen === false && s.screenOn && localScreen.length > 0) {
    const tracks = localScreen;
    localScreen = [];
    for (const t of tracks) {
      void room?.localParticipant.unpublishTrack(t, true).catch(() => undefined);
      t.stop();
    }
    s.set({ screenOn: false });
  }
  const changed = p.server_mute !== s.serverMute || p.server_deaf !== s.serverDeaf || p.can_speak !== s.canSpeak;
  if (!changed) return;
  s.set({ serverMute: p.server_mute, serverDeaf: p.server_deaf, canSpeak: p.can_speak });
  applyDeafen();
  void applyMic();
}

/** Devices for the settings dialog (labels need a granted permission). */
export async function listDevices(): Promise<{ inputs: MediaDeviceInfo[]; outputs: MediaDeviceInfo[]; cameras: MediaDeviceInfo[] }> {
  const mod = await import("livekit-client");
  const [inputs, outputs, cameras] = await Promise.all([
    mod.Room.getLocalDevices("audioinput", false).catch(() => []),
    mod.Room.getLocalDevices("audiooutput", false).catch(() => []),
    mod.Room.getLocalDevices("videoinput", false).catch(() => []),
  ]);
  return { inputs, outputs, cameras };
}

/** Connection facts for the Diagnostics tab (null fields when unknown). */
export type Diagnostics = {
  secure: boolean;
  micPermission: string;
  cameraPermission: string;
  connected: boolean;
  transport: string | null;
  rttMs: number | null;
  packetsLostPct: number | null;
  sendKbps: number | null;
  recvKbps: number | null;
};

async function permissionState(name: string): Promise<string> {
  try {
    const st = await navigator.permissions.query({ name: name as PermissionName });
    return st.state;
  } catch {
    return "unknown";
  }
}

/** Reads WebRTC stats of the current connection (two samples, 1s apart, for bitrates). */
export async function diagnostics(): Promise<Diagnostics> {
  const out: Diagnostics = {
    secure: typeof window !== "undefined" && window.isSecureContext && Boolean(navigator.mediaDevices),
    micPermission: await permissionState("microphone"),
    cameraPermission: await permissionState("camera"),
    connected: Boolean(room && room.state === "connected"),
    transport: null,
    rttMs: null,
    packetsLostPct: null,
    sendKbps: null,
    recvKbps: null,
  };
  const r = room;
  if (!r) return out;
  const sample = async () => {
    let sent = 0;
    let recv = 0;
    let lost = 0;
    let got = 0;
    const reports: RTCStatsReport[] = [];
    for (const pub of r.localParticipant.trackPublications.values()) {
      const rep = await pub.track?.getRTCStatsReport?.();
      if (rep) reports.push(rep);
    }
    for (const p of r.remoteParticipants.values()) {
      for (const pub of p.trackPublications.values()) {
        const rep = pub.isSubscribed ? await pub.track?.getRTCStatsReport?.() : undefined;
        if (rep) reports.push(rep);
      }
    }
    for (const rep of reports) {
      rep.forEach((s: Record<string, unknown>) => {
        if (s.type === "outbound-rtp") sent += Number(s.bytesSent ?? 0);
        if (s.type === "inbound-rtp") {
          recv += Number(s.bytesReceived ?? 0);
          lost += Number(s.packetsLost ?? 0);
          got += Number(s.packetsReceived ?? 0);
        }
        if (s.type === "candidate-pair" && s.nominated && s.state === "succeeded") {
          if (typeof s.currentRoundTripTime === "number") out.rttMs = Math.round(s.currentRoundTripTime * 1000);
          const local = rep.get(String(s.localCandidateId)) as Record<string, unknown> | undefined;
          if (local) out.transport = `${String(local.candidateType ?? "?")}/${String(local.protocol ?? "?")}`;
        }
      });
    }
    return { sent, recv, lost, got };
  };
  const a = await sample();
  await new Promise((res) => setTimeout(res, 1000));
  const b = await sample();
  out.sendKbps = Math.max(0, Math.round(((b.sent - a.sent) * 8) / 1000));
  out.recvKbps = Math.max(0, Math.round(((b.recv - a.recv) * 8) / 1000));
  const total = b.got + b.lost;
  out.packetsLostPct = total > 0 ? Math.round((b.lost / total) * 1000) / 10 : null;
  return out;
}
