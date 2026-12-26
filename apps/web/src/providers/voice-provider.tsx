"use client";

import { useAppSession } from "@/hooks/use-app-session";
import { useEffect, useRef, useState } from "react";

import { useShell } from "@/hooks/bff/use-shell";

import { ensurePrefs, joinVoice, leaveOnUnload, markUnloading, readResume, unlockAudio, setBlurred, setPtt, toggleDeaf, toggleMute } from "@/lib/voice/controller";
import { isTypingTarget, mouseCode } from "@/lib/voice/prefs";
import { useRealtimeFollow } from "@/providers/realtime-provider";
import { useVoiceStore } from "@/stores/voice-store";

/**
 * Mounted once in AppProviders, outside every page's AppShell: wires the
 * keyboard (push-to-talk, Ctrl+Shift+M / Ctrl+Shift+D), tab focus and tab
 * close to the voice controller, and keeps the current room's roster live on
 * every page. The LiveKit Room itself is module state in the controller.
 */
export function VoiceProvider({ children }: { children: React.ReactNode }) {
  const status = useVoiceStore((s) => s.status);
  const channelId = useVoiceStore((s) => s.target?.channelId);
  const inputMode = useVoiceStore((s) => s.prefs.inputMode);
  const pttKey = useVoiceStore((s) => s.prefs.pttKey);
  const inCall = status === "connected" || status === "reconnecting";

  useRealtimeFollow(channelId ? [channelId] : []);

  useEffect(() => {
    ensurePrefs();
  }, []);

  // Back into the call after F5 (the reload dropped the WebRTC connection).
  const [resume] = useState(() => (typeof window === "undefined" ? null : readResume()));
  const { status: authStatus } = useAppSession();
  const me = useShell(Boolean(resume) && authStatus === "authenticated").data?.me;
  const resumed = useRef(false);
  useEffect(() => {
    if (!resume || !me || resumed.current) return;
    resumed.current = true;
    void joinVoice(resume, { id: me.id, displayName: me.displayName, handle: me.handle, avatarSeed: me.avatarSeed });
  }, [resume, me]);

  useEffect(() => {
    if (!inCall) return;
    const ptt = inputMode === "ptt";
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.ctrlKey && e.shiftKey && !e.altKey && (e.code === "KeyM" || e.code === "KeyD")) {
        e.preventDefault();
        if (e.code === "KeyM") toggleMute();
        else toggleDeaf();
        return;
      }
      if (!ptt || e.code !== pttKey || e.repeat || isTypingTarget(e.target)) return;
      setPtt(true);
    };
    const onKeyUp = (e: KeyboardEvent) => {
      if (ptt && e.code === pttKey) setPtt(false);
    };
    const onMouseDown = (e: MouseEvent) => {
      if (ptt && mouseCode(e.button) === pttKey) setPtt(true);
    };
    const onMouseUp = (e: MouseEvent) => {
      if (ptt && mouseCode(e.button) === pttKey) setPtt(false);
    };
    const onBlur = () => setBlurred(ptt);
    const onFocus = () => setBlurred(false);
    const onVisibility = () => {
      if (document.visibilityState === "hidden") setBlurred(ptt);
    };
    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    window.addEventListener("mousedown", onMouseDown);
    window.addEventListener("mouseup", onMouseUp);
    window.addEventListener("blur", onBlur);
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onVisibility);
    if (ptt && !document.hasFocus()) setBlurred(true);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
      window.removeEventListener("mousedown", onMouseDown);
      window.removeEventListener("mouseup", onMouseUp);
      window.removeEventListener("blur", onBlur);
      window.removeEventListener("focus", onFocus);
      document.removeEventListener("visibilitychange", onVisibility);
      setBlurred(false);
    };
  }, [inCall, inputMode, pttKey]);

  // Browsers block call audio (and the level meters) until a user gesture,
  // e.g. after an F5 auto-rejoin: the first click or key anywhere unlocks it.
  const needsUnlock = useVoiceStore((s) => s.needsAudioUnlock);
  useEffect(() => {
    if (!inCall) return;
    const unlock = () => void unlockAudio();
    window.addEventListener("pointerdown", unlock, { capture: true });
    window.addEventListener("keydown", unlock, { capture: true });
    return () => {
      window.removeEventListener("pointerdown", unlock, { capture: true });
      window.removeEventListener("keydown", unlock, { capture: true });
    };
  }, [inCall, needsUnlock]);

  useEffect(() => {
    if (!inCall) return;
    // Capture phase: runs before LiveKit's own pagehide/beforeunload disconnect,
    // so the controller knows the drop is a reload, not a network failure.
    window.addEventListener("beforeunload", markUnloading, { capture: true });
    window.addEventListener("pagehide", leaveOnUnload, { capture: true });
    return () => {
      window.removeEventListener("beforeunload", markUnloading, { capture: true });
      window.removeEventListener("pagehide", leaveOnUnload, { capture: true });
    };
  }, [inCall]);

  return children;
}
