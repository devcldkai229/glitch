"use client";

/**
 * Short local cues (join, leave, mute, unmute, PTT) synthesised with WebAudio:
 * no assets to download, nothing sent anywhere.
 */

export type Cue = "join" | "leave" | "mute" | "unmute" | "ptt-on" | "ptt-off" | "peer-join" | "peer-leave";

const NOTES: Record<Cue, Array<[number, number]>> = {
  join: [[523, 0], [784, 0.09]],
  leave: [[659, 0], [440, 0.09]],
  "peer-join": [[660, 0], [880, 0.07]],
  "peer-leave": [[700, 0], [520, 0.07]],
  mute: [[392, 0]],
  unmute: [[587, 0]],
  "ptt-on": [[880, 0]],
  "ptt-off": [[660, 0]],
};

let ctx: AudioContext | null = null;

export function playCue(cue: Cue, volume = 0.06): void {
  if (typeof window === "undefined") return;
  try {
    ctx ??= new AudioContext();
    if (ctx.state === "suspended") void ctx.resume();
    const now = ctx.currentTime;
    const short = cue.startsWith("ptt") || cue === "mute" || cue === "unmute";
    const len = short ? 0.06 : 0.12;
    for (const [freq, at] of NOTES[cue]) {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = "sine";
      osc.frequency.value = freq;
      gain.gain.setValueAtTime(0.0001, now + at);
      gain.gain.exponentialRampToValueAtTime(volume, now + at + 0.01);
      gain.gain.exponentialRampToValueAtTime(0.0001, now + at + len);
      osc.connect(gain).connect(ctx.destination);
      osc.start(now + at);
      osc.stop(now + at + len + 0.02);
    }
  } catch {
    /* audio unavailable */
  }
}
