/**
 * GLITCH Assistant helpers (AI-3). Leaf module (no imports) so node --test
 * runs it directly.
 */

/** Messaging's fixed author id for assistant replies (enums.AssistantUserID). */
export const ASSISTANT_USER_ID = "01930000-0000-7000-8000-00000000a551";

export function isAssistantMessage(m: { kind?: string; authorId: string }): boolean {
  return m.kind === "BOT" && m.authorId === ASSISTANT_USER_ID;
}

/** True for a notification or member id that is the assistant. */
export function isAssistantUser(id: string | null | undefined): boolean {
  return id === ASSISTANT_USER_ID;
}

/** Removes the model's evidence markers ([E1], [K2]); sources are shown as chips. */
export function stripEvidenceRefs(md: string): string {
  return md
    .replace(/[ \t]*\[(?:E|K)\d{1,2}\]/g, "")
    .replace(/[ \t]+$/gm, "")
    .trim();
}

/** 0.82 → "82%". */
export function confidencePercent(value: number): string {
  const v = Number.isFinite(value) ? Math.min(1, Math.max(0, value)) : 0;
  return `${Math.round(v * 100)}%`;
}

type SourceLike = { message_id: string | null; channel_id: string | null };

/** Distinct message ids of the sources in this channel, in citation order. */
export function sourceMessageIds(sources: readonly SourceLike[], channelId: string): string[] {
  const out: string[] = [];
  for (const s of sources) {
    if (s.message_id && s.channel_id === channelId && !out.includes(s.message_id)) out.push(s.message_id);
  }
  return out;
}

/** "a, b ,, c" → ["a","b","c"]: at most 8 tags of 40 chars, lower-cased, unique. */
export function parseTags(raw: string): string[] {
  const out: string[] = [];
  for (const part of raw.split(",")) {
    const tag = part.trim().toLowerCase().slice(0, 40);
    if (tag && !out.includes(tag)) out.push(tag);
    if (out.length === 8) break;
  }
  return out;
}
