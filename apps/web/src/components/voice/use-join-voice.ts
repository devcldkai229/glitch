"use client";

import { useCallback } from "react";

import { useShell } from "@/hooks/bff/use-shell";
import { joinVoice } from "@/lib/voice/controller";
import type { VoiceTarget } from "@/stores/voice-store";

/**
 * Join a voice channel as the signed-in user. The display name labels the
 * LiveKit participant; the own profile is seeded into the roster so the
 * sidebar never refetches for it.
 */
export function useJoinVoice(): (target: VoiceTarget) => Promise<boolean> {
  const me = useShell().data?.me;
  return useCallback(
    (target: VoiceTarget) => {
      if (!me) return Promise.resolve(false);
      return joinVoice(target, { id: me.id, displayName: me.displayName, handle: me.handle, avatarSeed: me.avatarSeed });
    },
    [me],
  );
}
