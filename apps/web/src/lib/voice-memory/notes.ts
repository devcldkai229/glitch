/** Pure helpers for meeting notes (AI-11): no React, unit-tested. */

export type SummaryPart = { text: string } | { ref: string };

/** Split a summary into text and `[E#]` citation markers (shown as chips). */
export function splitCitations(summary: string): SummaryPart[] {
  const out: SummaryPart[] = [];
  const re = /\[(E\d{1,3})\]/g;
  let last = 0;
  for (let m = re.exec(summary); m; m = re.exec(summary)) {
    if (m.index > last) out.push({ text: summary.slice(last, m.index) });
    out.push({ ref: m[1] });
    last = m.index + m[0].length;
  }
  if (last < summary.length) out.push({ text: summary.slice(last) });
  return out;
}

/** Remove citation markers, for read-aloud. */
export function stripCitations(text: string): string {
  return text.replace(/\s*\[E\d{1,3}\]/g, "").replace(/\s{2,}/g, " ").trim();
}

/** Meeting offset in ms → "m:ss" or "h:mm:ss". */
export function clock(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const ss = String(s).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${ss}` : `${m}:${ss}`;
}

/** States that read as "no longer current" (struck through, sorted last). */
export const CLOSED_STATES = new Set(["SUPERSEDED", "REVOKED", "REJECTED"]);

/** The moves a person may make on an item, mirroring the service's USER_MOVES. */
export function itemMoves(kind: string, state: string): ("CONFIRMED_BY_USER" | "REVOKED" | "CONFIRMED" | "REJECTED")[] {
  if (kind === "DECISION" && ["PROPOSED", "CONTESTED", "AGREED_IN_TRANSCRIPT", "NEEDS_CONFIRMATION"].includes(state)) {
    return ["CONFIRMED_BY_USER", "REVOKED"];
  }
  if (kind === "ACTION" && state === "CANDIDATE") return ["CONFIRMED", "REJECTED"];
  if (kind === "ACTION" && state === "CONFIRMED") return ["REJECTED"];
  return [];
}

/** Group items by kind, current ones first, each group in meeting order. */
export function groupItems<T extends { kind: string; state: string; first_ms: number }>(items: readonly T[]) {
  const groups: Record<"DECISION" | "ACTION" | "QUESTION" | "TOPIC", T[]> = {
    DECISION: [],
    ACTION: [],
    QUESTION: [],
    TOPIC: [],
  };
  for (const i of items) {
    if (i.kind in groups) groups[i.kind as keyof typeof groups].push(i);
  }
  for (const k of Object.keys(groups) as (keyof typeof groups)[]) {
    groups[k].sort(
      (a, b) => Number(CLOSED_STATES.has(a.state)) - Number(CLOSED_STATES.has(b.state)) || a.first_ms - b.first_ms,
    );
  }
  return groups;
}

/** Live statuses: capture is running or waiting for consent. */
export const LIVE_STATUSES = new Set(["AWAITING_CONSENT", "STARTING", "ACTIVE", "PAUSED_CONSENT", "DEGRADED"]);
