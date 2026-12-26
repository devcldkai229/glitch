"use client";

import { useEffect, useState } from "react";

import { useVoiceStore } from "@/stores/voice-store";

export type MotionBudget = "full" | "minimal";

/**
 * How much decorative motion Home & Discover may use (GL-ADR-033): minimal
 * when the user prefers reduced motion, while a voice/camera/screen call is
 * live (the call gets the frame budget) or while the tab is hidden.
 */
export function useMotionBudget(): MotionBudget {
  const inCall = useVoiceStore((s) => s.status !== "idle");
  const [reduced, setReduced] = useState(false);
  const [hidden, setHidden] = useState(false);
  useEffect(() => {
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const onMq = () => setReduced(mq.matches);
    const onVis = () => setHidden(document.visibilityState === "hidden");
    onMq();
    onVis();
    mq.addEventListener("change", onMq);
    document.addEventListener("visibilitychange", onVis);
    return () => {
      mq.removeEventListener("change", onMq);
      document.removeEventListener("visibilitychange", onVis);
    };
  }, []);
  return reduced || inCall || hidden ? "minimal" : "full";
}
