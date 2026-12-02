/**
 * Server-only helpers shared by the Home & Discover BFF routes (GL-ADR-033).
 */

import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { upstreamJson } from "@/lib/bff/upstream";

import type { ProfileLite } from "./types";

/** Everyone the viewer blocked (Identity pages of 50; a few pages at most). */
export async function blockedIds(token: string, timeoutMs: number): Promise<Set<string>> {
  const out = new Set<string>();
  let cursor = "";
  for (let i = 0; i < 4; i++) {
    const page = await upstreamJson<{ items: { blocked_user_id: string }[]; next_cursor?: string }>(
      "identity",
      `/me/blocks?limit=50${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`,
      { token, timeoutMs },
    );
    for (const b of page.items ?? []) out.add(b.blocked_user_id);
    if (!page.next_cursor) break;
    cursor = page.next_cursor;
  }
  return out;
}

/** Display labels for user ids (soft-fail to {}). */
export async function profilesFor(ids: string[]): Promise<Record<string, ProfileLite>> {
  if (ids.length === 0) return {};
  const refs = await resolveBatchProfiles(ids, { timeoutMs: 2_500 }).catch(() => ({}));
  const out: Record<string, ProfileLite> = {};
  for (const [id, r] of Object.entries(refs)) {
    out[id] = { displayName: r.displayName, handle: r.handle, avatarSeed: r.avatarSeed ?? null };
  }
  return out;
}

export function qs(params: Record<string, string | number | undefined | null>): string {
  const u = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== null && v !== "") u.set(k, String(v));
  const s = u.toString();
  return s ? `?${s}` : "";
}
