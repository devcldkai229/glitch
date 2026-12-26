/**
 * Turns realtime frames into the phone's cache work. Pure (node --test).
 *
 * The web refetches a channel's whole history on any message event. The
 * phone keeps one merged list per channel instead, so it asks for less:
 * a new message → fetch after the last known seq; an edit, delete, reaction
 * or scan result → fetch a small window around that seq. Everything else
 * follows the shared routing (invalidate a query).
 */
import { routeEvent, routeResync, type EventData, type Invalidation, type ServerFrame } from "@glitch/client/realtime/routing";

export type Work =
  | { kind: "catchUp"; channelId: string }
  | { kind: "window"; channelId: string; seq: number }
  | { kind: "invalidate"; key: string }
  | { kind: "typing"; channelId: string; userId: string }
  | { kind: "typingDone"; channelId: string; userId: string }
  | { kind: "revoked"; channelIds: string[]; communityIds: string[] }
  | { kind: "fx"; trigger: Record<string, unknown> };

/** Query roots the phone has; other invalidations are ignored. */
function rootOf(i: Invalidation): string | null {
  switch (i.kind) {
    case "history":
      return `history:${i.channelId}`;
    case "workspace":
      return `workspace:${i.communityId}`;
    case "thread":
      return `thread:${i.threadId}`;
    case "pins":
      return `pins:${i.channelId}`;
    case "shell":
    case "notifications":
    case "readStates":
    case "dms":
      return i.kind;
    default:
      return null;
  }
}

const str = (v: unknown): string | null => (typeof v === "string" && v ? v : null);

export function planFrame(f: ServerFrame): Work[] {
  if (f.op === "ev" && f.d) {
    const ev = f.d as EventData;
    const p = (ev.payload ?? {}) as Record<string, unknown>;
    const channelId = str(ev.channel_id) ?? str(p.channel_id);
    if (ev.type === "cosmetic.trigger") {
      // An effect to play now (GL-ADR-034); no cache work.
      return str(p.trigger_id) ? [{ kind: "fx", trigger: p }] : [];
    }
    if (ev.type === "typing") {
      const user = str(p.user_id);
      return channelId && user ? [{ kind: "typing", channelId, userId: user }] : [];
    }
    const out: Work[] = [];
    for (const i of routeEvent(ev)) {
      if (i.kind === "history" && !str(p.thread_id)) {
        const seq = typeof ev.seq === "number" ? ev.seq : typeof p.seq === "number" ? p.seq : null;
        if (ev.type === "message.created") {
          out.push({ kind: "catchUp", channelId: i.channelId });
          const author = str(p.author_id);
          if (author) out.push({ kind: "typingDone", channelId: i.channelId, userId: author });
        } else if (seq !== null) {
          out.push({ kind: "window", channelId: i.channelId, seq });
        } else {
          out.push({ kind: "invalidate", key: `history:${i.channelId}` });
        }
        continue;
      }
      const key = rootOf(i);
      if (key) out.push({ kind: "invalidate", key });
    }
    return out;
  }
  if (f.op === "resync" && f.d) {
    const out: Work[] = [];
    for (const i of routeResync(f.d as Record<string, unknown>)) {
      if (i.kind === "history") {
        out.push({ kind: "catchUp", channelId: i.channelId });
        continue;
      }
      const key = rootOf(i);
      if (key) out.push({ kind: "invalidate", key });
    }
    return out;
  }
  if (f.op === "revoked" && f.d) {
    const d = f.d as { channel_ids?: string[]; community_ids?: string[] };
    return [
      { kind: "revoked", channelIds: d.channel_ids ?? [], communityIds: d.community_ids ?? [] },
      { kind: "invalidate", key: "shell" },
    ];
  }
  return [];
}

/** Collapses a burst: one catch-up per channel, unique windows and roots. */
export function coalesce(work: Work[]): Work[] {
  const seen = new Set<string>();
  const out: Work[] = [];
  const catchUps = new Set<string>();
  for (const w of work) if (w.kind === "catchUp") catchUps.add(w.channelId);
  for (const w of work) {
    let id: string;
    switch (w.kind) {
      case "catchUp":
        id = `c:${w.channelId}`;
        break;
      case "window":
        id = `w:${w.channelId}:${w.seq}`;
        break;
      case "invalidate":
        id = `i:${w.key}`;
        // A catch-up already refreshes that channel.
        if (w.key.startsWith("history:") && catchUps.has(w.key.slice(8))) continue;
        break;
      default:
        out.push(w);
        continue;
    }
    if (seen.has(id)) continue;
    seen.add(id);
    out.push(w);
  }
  return out;
}
