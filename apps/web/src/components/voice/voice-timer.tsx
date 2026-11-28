"use client";

import { useSyncExternalStore } from "react";

import { formatElapsed } from "@/lib/voice/roster";
import { cn } from "@/lib/utils";
import { useVoiceStore } from "@/stores/voice-store";

// One shared 1-second clock for every timer on the page (no interval per row).
const subscribers = new Set<() => void>();
let timer: ReturnType<typeof setInterval> | null = null;
function subscribe(cb: () => void) {
  subscribers.add(cb);
  timer ??= setInterval(() => subscribers.forEach((fn) => fn()), 1_000);
  return () => {
    subscribers.delete(cb);
    if (subscribers.size === 0 && timer) {
      clearInterval(timer);
      timer = null;
    }
  };
}
const nowSecond = () => Math.floor(Date.now() / 1000);

/**
 * How long the conversation in a voice room has been going (Discord-style
 * "0:03"): counted from when the first person joined an empty room; hidden
 * while the room is empty.
 */
export function VoiceTimer({ channelId, className }: { channelId: string; className?: string }) {
  const since = useVoiceStore((s) => (Object.keys(s.rosters[channelId] ?? {}).length > 0 ? s.roomSince[channelId] : undefined));
  const now = useSyncExternalStore(subscribe, nowSecond, () => 0);
  if (!since || now === 0) return null;
  const start = Date.parse(since);
  if (!Number.isFinite(start)) return null;
  return (
    <span className={cn("shrink-0 font-mono text-[12px] tabular-nums text-glitch-success", className)}>
      {formatElapsed(now * 1000 - start)}
    </span>
  );
}
