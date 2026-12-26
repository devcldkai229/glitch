/**
 * Groups consecutive messages: a message starts a new run (avatar, name,
 * time) when the author changes, more than 5 minutes passed, or the previous
 * one was a system message. Pure (node --test).
 */
import type { MessageWire } from "@glitch/client/messaging/wire";

const RUN_MS = 5 * 60_000;

export function isRunHead(prev: MessageWire | undefined, m: MessageWire): boolean {
  if (!prev) return true;
  if (prev.author_id !== m.author_id || prev.kind !== "USER" || m.kind !== "USER") return true;
  if (m.reply_to) return true;
  const gap = Date.parse(m.created_at) - Date.parse(prev.created_at);
  return !(gap >= 0 && gap < RUN_MS);
}
