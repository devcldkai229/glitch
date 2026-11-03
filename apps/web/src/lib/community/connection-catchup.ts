/**
 * Local catch-up / event-consistency helpers for Membership Studio-style
 * messaging preview. Does NOT allocate channel_seq — fixtures bring seq.
 */

import type { SampleMessage } from "../../data/community/types";

export type CatchUpEvent =
  | { type: "UPSERT"; message: SampleMessage }
  | { type: "TOMBSTONE"; id: string; seq: number; channelId: string; at: string }
  | {
      type: "STALE_EDIT";
      id: string;
      body: string;
      contentRevision: number;
      editedAt: string;
    };

/** Prefer higher seq; same seq keeps higher contentRevision / newer editedAt. */
export function mergeMessagesBySeq(
  existing: SampleMessage[],
  incoming: SampleMessage[],
): SampleMessage[] {
  const byId = new Map<string, SampleMessage>();
  const bySeq = new Map<number, string>();

  function put(m: SampleMessage) {
    const seq = m.seq ?? 0;
    const prevId = bySeq.get(seq);
    if (prevId && prevId !== m.id) {
      // Duplicate channel_seq — keep the richer / later revision
      const prev = byId.get(prevId)!;
      const keep =
        (m.contentRevision ?? 0) >= (prev.contentRevision ?? 0) ? m : prev;
      byId.delete(prevId);
      byId.set(keep.id, keep);
      bySeq.set(seq, keep.id);
      return;
    }
    const prior = byId.get(m.id);
    if (!prior) {
      byId.set(m.id, m);
      if (seq > 0) bySeq.set(seq, m.id);
      return;
    }
    const preferIncoming =
      (m.contentRevision ?? 0) > (prior.contentRevision ?? 0) ||
      (m.seq ?? 0) >= (prior.seq ?? 0);
    const next = preferIncoming ? { ...prior, ...m } : prior;
    byId.set(m.id, next);
    if (seq > 0) bySeq.set(seq, m.id);
  }

  for (const m of existing) put(m);
  for (const m of incoming) put(m);

  return [...byId.values()].sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0));
}

export function applyCatchUpEvents(
  messages: SampleMessage[],
  events: CatchUpEvent[],
): SampleMessage[] {
  let next = [...messages];

  for (const ev of events) {
    if (ev.type === "UPSERT") {
      next = mergeMessagesBySeq(next, [ev.message]);
      continue;
    }
    if (ev.type === "TOMBSTONE") {
      next = next.map((m) =>
        m.id === ev.id || m.seq === ev.seq
          ? {
              ...m,
              status: "DELETED" as const,
              body: "",
              deletedAt: ev.at,
              contentRevision: (m.contentRevision ?? 1) + 1,
            }
          : m,
      );
      continue;
    }
    if (ev.type === "STALE_EDIT") {
      next = next.map((m) => {
        if (m.id !== ev.id) return m;
        // Ignore older revision (stale duplicate update)
        if ((m.contentRevision ?? 0) >= ev.contentRevision) return m;
        return {
          ...m,
          body: ev.body,
          contentRevision: ev.contentRevision,
          editedAt: ev.editedAt,
          status: "ACTIVE" as const,
        };
      });
    }
  }

  return next.sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0));
}

/** Deterministic §8 demo batch for a channel (out-of-order, dup, gap, stale edit, tombstone). */
export function buildEventConsistencyDemo(
  channelId: string,
  baseSeq: number,
  authorId: string,
): CatchUpEvent[] {
  const t0 = "2026-11-03T12:00:00.000Z";
  const gapMsg: SampleMessage = {
    id: `catchup-gap-${channelId}-${baseSeq + 2}`,
    channelId,
    authorId,
    body: "Catch-up fill for missing seq gap (local fixture).",
    createdAt: t0,
    reactions: [],
    attachments: [],
    seq: baseSeq + 2,
    status: "ACTIVE",
    version: 1,
    contentRevision: 1,
    isUnreadBoundary: true,
  };
  const oooLate: SampleMessage = {
    id: `catchup-ooo-${channelId}-${baseSeq + 1}`,
    channelId,
    authorId,
    body: "Out-of-order event arriving after a higher seq.",
    createdAt: "2026-11-03T11:59:50.000Z",
    reactions: [],
    attachments: [],
    seq: baseSeq + 1,
    status: "ACTIVE",
    version: 1,
    contentRevision: 1,
  };
  const dup: SampleMessage = {
    ...gapMsg,
    id: `catchup-dup-${channelId}-${baseSeq + 2}`,
    body: "Duplicate delivery of same channel_seq — should collapse.",
    contentRevision: 1,
  };
  const edited: SampleMessage = {
    id: `catchup-edit-${channelId}-${baseSeq + 3}`,
    channelId,
    authorId,
    body: "Edited after catch-up (revision 2).",
    createdAt: "2026-11-03T12:01:00.000Z",
    reactions: [],
    attachments: [],
    seq: baseSeq + 3,
    status: "ACTIVE",
    version: 2,
    contentRevision: 2,
    editedAt: "2026-11-03T12:02:00.000Z",
  };

  return [
    { type: "UPSERT", message: gapMsg },
    { type: "UPSERT", message: oooLate },
    { type: "UPSERT", message: dup },
    { type: "UPSERT", message: edited },
    {
      type: "STALE_EDIT",
      id: edited.id,
      body: "Stale older edit — must be ignored.",
      contentRevision: 1,
      editedAt: "2026-11-03T12:01:30.000Z",
    },
    {
      type: "TOMBSTONE",
      id: oooLate.id,
      seq: oooLate.seq!,
      channelId,
      at: "2026-11-03T12:03:00.000Z",
    },
  ];
}

/** Sort helpers for timeline presentation by channel_seq. */
export function sortMessagesBySeq(messages: SampleMessage[]): SampleMessage[] {
  return [...messages].sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0));
}
