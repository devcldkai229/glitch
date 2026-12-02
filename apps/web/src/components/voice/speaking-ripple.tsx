"use client";

import { cn } from "@/lib/utils";
import { useVoiceStore } from "@/stores/voice-store";

/**
 * Wraps an avatar: while this person talks, a green ring sits on the avatar
 * and two rings radiate outward from it (sound waves spreading), like the
 * Discord speaking indicator. Static ring only under reduced motion.
 */
export function SpeakingRipple({
  userId,
  children,
  className,
}: {
  userId: string;
  children: React.ReactNode;
  className?: string;
}) {
  const speaking = useVoiceStore((s) => Boolean(s.speaking[userId]));
  return (
    <span className={cn("relative inline-flex shrink-0 rounded-full", className)}>
      {speaking ? (
        <>
          <span aria-hidden className="voice-ripple pointer-events-none absolute inset-0 rounded-full border-2 border-glitch-success" />
          <span
            aria-hidden
            className="voice-ripple pointer-events-none absolute inset-0 rounded-full border-2 border-glitch-success"
            style={{ animationDelay: "0.7s" }}
          />
        </>
      ) : null}
      <span
        className={cn(
          "relative inline-flex rounded-full transition-shadow duration-150",
          speaking && "shadow-[0_0_0_2px_var(--glitch-success)]",
        )}
      >
        {children}
      </span>
    </span>
  );
}

/** Whether anyone in this voice room is talking right now (channel icon). */
export function useRoomSpeaking(channelId: string): boolean {
  return useVoiceStore((s) => {
    const room = s.rosters[channelId];
    if (!room) return false;
    for (const id of Object.keys(room)) if (s.speaking[id]) return true;
    return false;
  });
}
