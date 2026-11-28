"use client";

/**
 * The only voice sounds: a soft two-note chime when you join a voice channel
 * and the reverse when you leave (turn off in Voice settings). No beeps for
 * mute, push-to-talk or other people coming and going: those are shown on
 * screen instead. Synthesised locally with WebAudio (no assets, nothing sent).
 */

export type Cue = "join" | "leave";

// Gentle major-third chime, bell-like (sine + quiet octave, slow decay).
const NOTES: Record<Cue, number[]> = {
  join: [587.33, 739.99], // D5 → F#5
  leave: [739.99, 587.33], // F#5 → D5
};

let ctx: AudioContext | null = null;

export function playCue(cue: Cue, volume = 0.035): void {
  if (typeof window === "undefined") return;
  try {
    ctx ??= new AudioContext();
    if (ctx.state === "suspended") void ctx.resume();
    const start = ctx.currentTime + 0.01;
    NOTES[cue].forEach((freq, i) => {
      const at = start + i * 0.11;
      for (const [mult, gainMul] of [
        [1, 1],
        [2, 0.18],
      ] as const) {
        const osc = ctx!.createOscillator();
        const gain = ctx!.createGain();
        osc.type = "sine";
        osc.frequency.value = freq * mult;
        gain.gain.setValueAtTime(0.0001, at);
        gain.gain.linearRampToValueAtTime(volume * gainMul, at + 0.015);
        gain.gain.exponentialRampToValueAtTime(0.0001, at + 0.38);
        osc.connect(gain).connect(ctx!.destination);
        osc.start(at);
        osc.stop(at + 0.4);
      }
    });
  } catch {
    /* audio unavailable */
  }
}
