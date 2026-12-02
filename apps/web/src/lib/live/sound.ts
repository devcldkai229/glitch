"use client";

import { useSyncExternalStore } from "react";

/**
 * Whether the viewer turned the live sound on (the player starts muted for
 * autoplay rules). Gift sounds follow it: a muted viewer never hears gifts,
 * and once they unmuted (a user gesture) the browser lets gift audio play.
 */
let on = false;
const listeners = new Set<() => void>();

export function setLiveSound(v: boolean) {
  if (on === v) return;
  on = v;
  listeners.forEach((l) => l());
}

export function useLiveSound(): boolean {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    () => on,
    () => false,
  );
}
