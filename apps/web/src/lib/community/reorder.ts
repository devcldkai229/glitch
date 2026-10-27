/**
 * Fractional-style reorder helpers compatible with future before_id / after_id + version.
 */

export type OrderedItem = { id: string; position: number; version: number };

export type ReorderResult =
  | { ok: true; items: OrderedItem[]; movedId: string }
  | { ok: false; reason: string; conflict?: true };

/**
 * Move `id` before `beforeId` (or after `afterId` if beforeId null).
 * Expects expectedVersion to match current item version.
 */
export function moveRelative(
  items: OrderedItem[],
  id: string,
  opts: {
    beforeId?: string | null;
    afterId?: string | null;
    expectedVersion: number;
  },
): ReorderResult {
  const current = items.find((i) => i.id === id);
  if (!current) return { ok: false, reason: "Item not found." };
  if (current.version !== opts.expectedVersion) {
    return {
      ok: false,
      reason: "Version conflict — refresh and try again.",
      conflict: true,
    };
  }

  const others = items
    .filter((i) => i.id !== id)
    .sort((a, b) => a.position - b.position);

  let insertAt = others.length;
  if (opts.beforeId) {
    const idx = others.findIndex((i) => i.id === opts.beforeId);
    if (idx === -1) return { ok: false, reason: "before_id not found." };
    insertAt = idx;
  } else if (opts.afterId) {
    const idx = others.findIndex((i) => i.id === opts.afterId);
    if (idx === -1) return { ok: false, reason: "after_id not found." };
    insertAt = idx + 1;
  }

  const nextList = [...others];
  nextList.splice(insertAt, 0, current);

  const repositioned = nextList.map((item, index) => ({
    ...item,
    position: (index + 1) * 1024,
    version: item.id === id ? item.version + 1 : item.version,
  }));

  return { ok: true, items: repositioned, movedId: id };
}

/** Move one step up/down within a sibling list. */
export function moveStep(
  items: OrderedItem[],
  id: string,
  direction: "up" | "down",
  expectedVersion: number,
): ReorderResult {
  const sorted = [...items].sort((a, b) => a.position - b.position);
  const idx = sorted.findIndex((i) => i.id === id);
  if (idx === -1) return { ok: false, reason: "Item not found." };
  const swapWith = direction === "up" ? idx - 1 : idx + 1;
  if (swapWith < 0 || swapWith >= sorted.length) {
    return { ok: false, reason: "Already at edge." };
  }
  if (direction === "up") {
    return moveRelative(items, id, {
      beforeId: sorted[swapWith]!.id,
      expectedVersion,
    });
  }
  return moveRelative(items, id, {
    afterId: sorted[swapWith]!.id,
    expectedVersion,
  });
}
