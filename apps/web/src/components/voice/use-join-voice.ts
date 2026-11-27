"use client";

import { useCallback } from "react";

import { useShellUser } from "@/hooks/use-shell-user";
import { joinVoice } from "@/lib/voice/controller";
import type { VoiceTarget } from "@/stores/voice-store";

/** Join a voice channel as the signed-in user (display name labels the LiveKit participant). */
export function useJoinVoice(): (target: VoiceTarget) => Promise<boolean> {
  const me = useShellUser();
  const name = me?.displayName ?? "";
  return useCallback((target: VoiceTarget) => joinVoice(target, name), [name]);
}
