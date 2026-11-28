import { create } from "zustand";

/** Desktop navigation rail width (px). Dragging past RAIL_EXPAND_AT shows labels next to icons. */
export const RAIL_MIN = 72;
export const RAIL_MAX = 260;
export const RAIL_EXPAND_AT = 150;
const RAIL_KEY = "glitch.railWidth";

export function clampRail(px: number): number {
  return Math.round(Math.min(RAIL_MAX, Math.max(RAIL_MIN, px)));
}

/** Per-browser convenience only; storage can be blocked, so every access is guarded. */
export function readRailWidth(): number | null {
  try {
    const v = Number(window.localStorage.getItem(RAIL_KEY));
    return Number.isFinite(v) && v > 0 ? clampRail(v) : null;
  } catch {
    return null;
  }
}

export function saveRailWidth(px: number): void {
  try {
    window.localStorage.setItem(RAIL_KEY, String(clampRail(px)));
  } catch {
    /* storage unavailable: the width just isn't remembered */
  }
}

/** Community sidebar (channel list) width (px). */
export const SIDEBAR_MIN = 200;
export const SIDEBAR_MAX = 440;
export const SIDEBAR_DEFAULT = 260;
const SIDEBAR_KEY = "glitch.communitySidebarWidth";

export function clampSidebar(px: number): number {
  return Math.round(Math.min(SIDEBAR_MAX, Math.max(SIDEBAR_MIN, px)));
}

export function readSidebarWidth(): number | null {
  try {
    const v = Number(window.localStorage.getItem(SIDEBAR_KEY));
    return Number.isFinite(v) && v > 0 ? clampSidebar(v) : null;
  } catch {
    return null;
  }
}

export function saveSidebarWidth(px: number): void {
  try {
    window.localStorage.setItem(SIDEBAR_KEY, String(clampSidebar(px)));
  } catch {
    /* not remembered */
  }
}

type UiState = {
  sidebarOpen: boolean;
  setSidebarOpen: (open: boolean) => void;
  toggleSidebar: () => void;
  railWidth: number;
  setRailWidth: (px: number) => void;
  sidebarWidth: number;
  setSidebarWidth: (px: number) => void;
};

export const useUiStore = create<UiState>((set) => ({
  sidebarOpen: false,
  setSidebarOpen: (open) => set({ sidebarOpen: open }),
  toggleSidebar: () => set((state) => ({ sidebarOpen: !state.sidebarOpen })),
  // Server and first client render use the default; the stored width is applied after mount.
  railWidth: RAIL_MIN,
  setRailWidth: (px) => set({ railWidth: clampRail(px) }),
  sidebarWidth: SIDEBAR_DEFAULT,
  setSidebarWidth: (px) => set({ sidebarWidth: clampSidebar(px) }),
}));

export const useRailExpanded = () => useUiStore((s) => s.railWidth >= RAIL_EXPAND_AT);
