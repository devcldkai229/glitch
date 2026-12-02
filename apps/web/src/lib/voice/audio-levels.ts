"use client";

/**
 * Live voice levels (GL-ADR-032): one WebAudio AnalyserNode per microphone
 * this tab receives (plus its own), read by a single requestAnimationFrame
 * loop. Listeners get per-user band levels (0..1) every frame and write them
 * straight into the DOM (sound-wave bars), so React never re-renders at
 * frame rate. The same signal drives "is speaking" with a short hold, which
 * reacts faster than the SFU's active-speaker updates.
 */

export const BANDS = 5;
/** RMS above which a person counts as speaking (fake/real mics ≈ 0.02+ when talking). */
const SPEAK_THRESHOLD = 0.018;
/** Keep "speaking" this long after the level drops (no flicker between words). */
const HOLD_MS = 280;
/** ~30 updates per second is smooth enough and half the work of 60. */
const FRAME_MS = 33;

type Entry = {
  source: MediaStreamAudioSourceNode;
  analyser: AnalyserNode;
  track: MediaStreamTrack;
  time: Float32Array<ArrayBuffer>;
  lastLoud: number;
};

type Listener = (bands: number[], level: number) => void;

let ctx: AudioContext | null = null;
const entries = new Map<string, Entry>();
const listeners = new Map<string, Set<Listener>>();
const speaking = new Set<string>();
let speakingListener: ((ids: string[]) => void) | null = null;
let raf = 0;
let last = 0;
const SILENT = new Array<number>(BANDS).fill(0);

function audioContext(): AudioContext | null {
  if (typeof window === "undefined" || typeof AudioContext === "undefined") return null;
  ctx ??= new AudioContext();
  if (ctx.state === "suspended") void ctx.resume().catch(() => undefined);
  return ctx;
}

/**
 * Resume the meters' AudioContext. Browsers keep it suspended until a user
 * gesture (e.g. right after an F5 auto-rejoin): call from a click / key handler.
 */
export function resumeLevels(): void {
  if (ctx && ctx.state === "suspended") void ctx.resume().catch(() => undefined);
}

/** Called with the full speaking set whenever it changes. */
export function onSpeakingChange(fn: ((ids: string[]) => void) | null): void {
  speakingListener = fn;
}

/** Start measuring one person's microphone (replaces a previous track). */
export function attachLevel(userId: string, track: MediaStreamTrack | undefined | null): void {
  if (!track) return;
  const cur = entries.get(userId);
  if (cur?.track === track) return;
  detachLevel(userId);
  const ac = audioContext();
  if (!ac) return;
  try {
    const source = ac.createMediaStreamSource(new MediaStream([track]));
    const analyser = ac.createAnalyser();
    analyser.fftSize = 512;
    source.connect(analyser); // not to destination: playback is the <audio> element's job
    entries.set(userId, {
      source,
      analyser,
      track,
      time: new Float32Array(new ArrayBuffer(analyser.fftSize * 4)),
      lastLoud: 0,
    });
    start();
  } catch {
    /* a track WebAudio cannot read: no wave for that person */
  }
}

/** Whether this tab measures that person's microphone. */
export function isMeasured(userId: string): boolean {
  return entries.has(userId);
}

export function detachLevel(userId: string): void {
  const e = entries.get(userId);
  if (!e) return;
  try {
    e.source.disconnect();
  } catch {
    /* already disconnected */
  }
  entries.delete(userId);
  emit(userId, SILENT, 0);
  if (speaking.delete(userId)) speakingListener?.([...speaking]);
}

export function detachAllLevels(): void {
  for (const id of [...entries.keys()]) detachLevel(id);
  cancelAnimationFrame(raf);
  raf = 0;
}

/** Subscribe to one person's levels; returns the unsubscribe function. */
export function subscribeLevel(userId: string, fn: Listener): () => void {
  let set = listeners.get(userId);
  if (!set) {
    set = new Set();
    listeners.set(userId, set);
  }
  set.add(fn);
  return () => {
    set.delete(fn);
    if (set.size === 0) listeners.delete(userId);
  };
}

function emit(userId: string, bands: number[], level: number) {
  listeners.get(userId)?.forEach((fn) => fn(bands, level));
}

function start() {
  if (raf || typeof requestAnimationFrame === "undefined") return;
  const tick = (now: number) => {
    raf = entries.size > 0 ? requestAnimationFrame(tick) : 0;
    if (now - last < FRAME_MS || document.visibilityState === "hidden") return;
    last = now;
    let changed = false;
    for (const [userId, e] of entries) {
      e.analyser.getFloatTimeDomainData(e.time);
      let sum = 0;
      for (let i = 0; i < e.time.length; i++) sum += e.time[i] * e.time[i];
      const rms = Math.sqrt(sum / e.time.length);
      if (rms > SPEAK_THRESHOLD) e.lastLoud = now;
      const isSpeaking = now - e.lastLoud < HOLD_MS && e.track.enabled && e.track.readyState === "live";
      if (isSpeaking !== speaking.has(userId)) {
        if (isSpeaking) speaking.add(userId);
        else speaking.delete(userId);
        changed = true;
      }
      if (!listeners.has(userId)) continue;
      // Bars follow loudness (all of them move with the voice), each shaped by
      // its slice of the waveform so neighbours differ like a real sound wave.
      // Square-root scale ≈ perceived loudness: quiet speech still moves the bars.
      const level = isSpeaking ? Math.min(1, Math.sqrt(rms) * 2.6) : 0;
      const seg = Math.floor(e.time.length / BANDS);
      const segRms: number[] = [];
      let maxSeg = 1e-6;
      for (let b = 0; b < BANDS; b++) {
        let ss = 0;
        for (let i = b * seg; i < (b + 1) * seg; i++) ss += e.time[i] * e.time[i];
        const r = Math.sqrt(ss / seg);
        segRms.push(r);
        maxSeg = Math.max(maxSeg, r);
      }
      // Centre bars a little taller (classic wave shape).
      const shape = [0.7, 0.9, 1, 0.9, 0.7];
      const bands = segRms.map((r, b) => Math.min(1, level * shape[b % shape.length] * (0.55 + 0.45 * (r / maxSeg))));
      emit(userId, bands, level);
    }
    if (changed) speakingListener?.([...speaking]);
  };
  raf = requestAnimationFrame(tick);
}
