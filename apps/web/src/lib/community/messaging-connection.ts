import type { MessagingConnectionState } from "@/data/community/types";

export const MESSAGING_CONNECTION_STATES: MessagingConnectionState[] = [
  "CONNECTED",
  "RECONNECTING",
  "CATCHING_UP",
  "OFFLINE",
  "SYNC_INTERRUPTED",
  "ACCESS_REVOKED",
];

export function connectionBlocksSend(
  state: MessagingConnectionState,
): boolean {
  return (
    state === "OFFLINE" ||
    state === "RECONNECTING" ||
    state === "CATCHING_UP" ||
    state === "ACCESS_REVOKED" ||
    state === "SYNC_INTERRUPTED"
  );
}

export function connectionBlocksHistory(
  state: MessagingConnectionState,
): boolean {
  return (
    state === "OFFLINE" ||
    state === "SYNC_INTERRUPTED" ||
    state === "ACCESS_REVOKED"
  );
}

/** promptui4 §3 human-facing labels — local preview only. */
export function connectionBannerCopy(state: MessagingConnectionState): {
  label: string;
  detail: string;
  tone: "ok" | "warn" | "danger" | "info";
  showRetry: boolean;
} | null {
  switch (state) {
    case "CONNECTED":
      return null;
    case "RECONNECTING":
      return {
        label: "Reconnecting…",
        detail: "Local preview — draft kept. Not a live WebSocket.",
        tone: "warn",
        showRetry: false,
      };
    case "CATCHING_UP":
      return {
        label: "Catching up on messages…",
        detail: "Simulated gap fill — no server sequence ACK.",
        tone: "info",
        showRetry: false,
      };
    case "OFFLINE":
      return {
        label: "You're offline. Your messages aren't being sent.",
        detail: "Draft stays in the composer. History backfill blocked in this preview.",
        tone: "warn",
        showRetry: true,
      };
    case "SYNC_INTERRUPTED":
      return {
        label: "Couldn't finish syncing. Try again.",
        detail: "Retry restores CONNECTED locally only — no real backfill.",
        tone: "danger",
        showRetry: true,
      };
    case "ACCESS_REVOKED":
      return {
        label: "You no longer have access to this channel.",
        detail: "Protected messages are hidden in this preview. Drafts are kept.",
        tone: "danger",
        showRetry: false,
      };
    default:
      return null;
  }
}

export const REACTION_EMOJI_PICKER = [
  "👍",
  "👎",
  "❤️",
  "🔥",
  "👀",
  "🎉",
  "😄",
  "😮",
  "😢",
  "🙏",
  "✅",
  "🚀",
] as const;
