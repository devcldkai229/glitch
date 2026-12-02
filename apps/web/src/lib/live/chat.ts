/**
 * Live chat helpers (GL-ADR-045). Pure (node --test): merging lane frames
 * into the visible list, @mentions, and the emoji set of the picker.
 */

export type ChatReply = { id: string; user_id: string; text: string };

export type ChatLine = {
  id: string;
  user_id: string;
  text: string;
  at: string;
  /** Stage role of the author (HOST, COHOST), as the lane stamped it. */
  role?: string;
  /** The message answered, as the lane quoted it. */
  reply?: ChatReply;
  gift?: { sku: string; quantity: number; tier?: string; effect?: { item_id: string; revision: number } };
};

/** Lines kept on screen: older ones leave (the lane keeps the recent history). */
export const MAX_CHAT_LINES = 200;

/**
 * Adds lines in arrival order, once each (history after a reconnect repeats
 * lines already shown), keeping the newest MAX_CHAT_LINES.
 */
export function mergeLines(prev: readonly ChatLine[], add: readonly ChatLine[]): ChatLine[] {
  if (add.length === 0) return prev as ChatLine[];
  const seen = new Set(prev.map((l) => l.id));
  const out = [...prev];
  for (const l of add) {
    if (!l || typeof l.id !== "string" || seen.has(l.id)) continue;
    seen.add(l.id);
    out.push(l);
  }
  return out.length > MAX_CHAT_LINES ? out.slice(out.length - MAX_CHAT_LINES) : out;
}

const MENTION = /@([\p{L}\p{N}_.]{2,32})/gu;

/** Does text mention one of names (handle or display name, case-insensitive)? */
export function mentionsOf(text: string, names: readonly string[]): boolean {
  if (!names.length) return false;
  const lower = names.map((n) => n.toLowerCase());
  for (const m of text.matchAll(MENTION)) {
    const tag = m[1].toLowerCase();
    if (lower.some((n) => n === tag || n.replace(/\s+/g, "") === tag || n.split(/\s+/)[0] === tag)) return true;
  }
  return false;
}

/** The @query being typed at the end of the input, or null. */
export function mentionQuery(text: string): string | null {
  const m = /(?:^|\s)@([\p{L}\p{N}_.]{0,32})$/u.exec(text);
  return m ? m[1] : null;
}

/** Splits text so known @handles can be highlighted (unknown @words stay plain). */
export function splitMentions(text: string, handles: readonly string[]): { text: string; mention: boolean }[] {
  const known = new Set(handles.map((h) => h.toLowerCase()));
  const out: { text: string; mention: boolean }[] = [];
  let last = 0;
  for (const m of text.matchAll(MENTION)) {
    const i = m.index ?? 0;
    if (!known.has(m[1].toLowerCase())) continue;
    if (i > last) out.push({ text: text.slice(last, i), mention: false });
    out.push({ text: m[0], mention: true });
    last = i + m[0].length;
  }
  if (last < text.length) out.push({ text: text.slice(last), mention: false });
  return out.length ? out : [{ text, mention: false }];
}

/** The picker's emoji: reactions people use on a live, nothing exotic. */
export const CHAT_EMOJI = [
  "😀", "😂", "🤣", "😍", "🥰", "😎", "🤩", "😮",
  "😢", "😡", "🥺", "🤔", "🙏", "👏", "🙌", "👍",
  "👋", "💪", "🔥", "✨", "💯", "🎉", "🎶", "❤️",
  "💜", "💙", "💚", "🧡", "⭐", "🌸", "🎮", "🏆",
] as const;
