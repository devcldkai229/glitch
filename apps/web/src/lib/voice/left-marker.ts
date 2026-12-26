/**
 * The voice channel this tab left on purpose. Clicking that channel in the
 * sidebar then only opens its page; coming back takes the Join button. Kept in
 * sessionStorage so it survives F5, and dropped by the next real join.
 */
const KEY = "glitch.voice.left.v1";

type Store = Pick<Storage, "getItem" | "setItem" | "removeItem">;
const tab = (): Store | null => {
  try {
    return typeof window === "undefined" ? null : window.sessionStorage;
  } catch {
    return null;
  }
};

export function markLeft(channelId: string, s: Store | null = tab()): void {
  try {
    s?.setItem(KEY, channelId);
  } catch {
    /* without storage the sidebar joins as before */
  }
}

export function clearLeft(s: Store | null = tab()): void {
  try {
    s?.removeItem(KEY);
  } catch {
    /* ignore */
  }
}

export function leftOnPurpose(channelId: string, s: Store | null = tab()): boolean {
  try {
    return s?.getItem(KEY) === channelId;
  } catch {
    return false;
  }
}
