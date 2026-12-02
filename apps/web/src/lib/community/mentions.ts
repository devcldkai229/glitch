/**
 * Messaging mention encoding: `<@userId>`, `<@&roleId>`, `@everyone`, `@here`.
 * The body stores ids, never display names, so a rename never breaks a mention.
 */

export type MentionSegment =
  | { kind: "text"; text: string }
  | { kind: "user"; id: string }
  | { kind: "role"; id: string }
  | { kind: "everyone"; text: "@everyone" | "@here" };

const UUID = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}";
const TOKEN_RE = new RegExp(`<@(&?)(${UUID})>|(?<![\\w@])@(everyone|here)\\b`, "g");

/** Split a body into plain text and mention segments (order preserved). */
export function splitMentions(text: string): MentionSegment[] {
  const out: MentionSegment[] = [];
  let last = 0;
  for (const m of text.matchAll(TOKEN_RE)) {
    const at = m.index ?? 0;
    if (at > last) out.push({ kind: "text", text: text.slice(last, at) });
    if (m[2]) out.push(m[1] ? { kind: "role", id: m[2].toLowerCase() } : { kind: "user", id: m[2].toLowerCase() });
    else out.push({ kind: "everyone", text: `@${m[3]}` as "@everyone" | "@here" });
    last = at + m[0].length;
  }
  if (last < text.length) out.push({ kind: "text", text: text.slice(last) });
  return out;
}

/** Plain-text rendering (reply excerpts, previews): ids become @names. */
export function mentionsToPlainText(text: string, nameOf: (userId: string) => string | undefined): string {
  return splitMentions(text)
    .map((s) => {
      if (s.kind === "text") return s.text;
      if (s.kind === "user") return `@${nameOf(s.id) ?? "member"}`;
      if (s.kind === "role") return "@role";
      return s.text;
    })
    .join("");
}

/**
 * Composer → wire: every `@handle` the author picked from the mention list
 * becomes `<@userId>`. Handles typed by hand but never picked stay plain text,
 * so nobody is notified by accident.
 */
export function encodeMentions(text: string, picked: ReadonlyMap<string, string>): string {
  if (picked.size === 0) return text;
  return text.replace(/(?<![\w@<])@([a-z0-9_]{3,32})\b/gi, (whole, handle: string) => {
    const id = picked.get(handle.toLowerCase());
    return id ? `<@${id}>` : whole;
  });
}
