import type { MessagingConnectionState } from "@/data/community/types";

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

/** Banner for a connection state: i18n key prefix (`connection.<STATE>`) and look. */
export function connectionBannerCopy(state: MessagingConnectionState): {
  key: string;
  tone: "ok" | "warn" | "danger" | "info";
  showRetry: boolean;
} | null {
  switch (state) {
    case "RECONNECTING":
      return { key: "connection.RECONNECTING", tone: "warn", showRetry: false };
    case "CATCHING_UP":
      return { key: "connection.CATCHING_UP", tone: "info", showRetry: false };
    case "OFFLINE":
      return { key: "connection.OFFLINE", tone: "warn", showRetry: true };
    case "SYNC_INTERRUPTED":
      return { key: "connection.SYNC_INTERRUPTED", tone: "danger", showRetry: true };
    case "ACCESS_REVOKED":
      return { key: "connection.ACCESS_REVOKED", tone: "danger", showRetry: false };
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
