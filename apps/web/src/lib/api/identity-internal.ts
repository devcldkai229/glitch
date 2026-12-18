/**
 * Server-only Identity internal APIs (X-Glitch-Internal-Key).
 * Never import from client components or expose the key to the browser.
 */

import { IdentityApiError } from "@/lib/api/errors";
import type { ProfileRef } from "@/lib/community/mappers";
import { avatarRef } from "@/lib/profile/avatar-ref";
import { identityUrl, resolveIdentityApi } from "@/lib/identity-url";

export type ResolveBatchItemDto = {
  id: string;
  found: boolean;
  handle?: string;
  display_name?: string;
  avatar_kind?: string;
  status?: string;
  profile_visibility?: string;
  avatar_style?: string | null;
  avatar_seed?: string | null;
  avatar_object_key?: string | null;
};

/**
 * The internal key only travels to Identity's own port (IDENTITY_INTERNAL_URL).
 * The edge blocks /identity/internal (DRIFT-15), so without a direct URL the
 * internal APIs are simply unavailable instead of leaking the key to Traefik.
 */
function internalKey(): string | null {
  if (resolveIdentityApi().mode !== "direct") return null;
  const key = (process.env.IDENTITY_INTERNAL_KEY ?? "").trim();
  return key || null;
}

/**
 * Resolve user ids → ProfileRef map.
 * Returns empty map if IDENTITY_INTERNAL_KEY is unset (hydrate still works; labels "…").
 */
export async function resolveBatchProfiles(
  userIds: string[],
  opts?: { timeoutMs?: number },
): Promise<Record<string, ProfileRef>> {
  const unique = [...new Set(userIds.filter(Boolean))];
  if (unique.length === 0) return {};

  const key = internalKey();
  if (!key) return {};

  const timeoutMs = opts?.timeoutMs ?? 8_000;
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), timeoutMs);
  try {
    const res = await fetch(identityUrl("/internal/users/resolve-batch"), {
      method: "POST",
      signal: ctrl.signal,
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
        "X-Glitch-Internal-Key": key,
      },
      body: JSON.stringify({ user_ids: unique }),
      cache: "no-store",
    });
    if (!res.ok) {
      // Soft-fail: missing labels must not break shell hydrate.
      return {};
    }
    const body = (await res.json()) as { items?: ResolveBatchItemDto[] };
    const out: Record<string, ProfileRef> = {};
    for (const it of body.items ?? []) {
      if (!it.found) continue;
      const displayName = it.display_name || it.handle || "…";
      const handle = it.handle || it.id.slice(0, 8);
      out[it.id] = {
        displayName,
        handle,
        lettermark: displayName.slice(0, 1).toUpperCase(),
        avatarSeed: avatarRef(it),
      };
    }
    return out;
  } catch {
    return {};
  } finally {
    clearTimeout(timer);
  }
}

/** Hard failure variant for callers that require Identity. */
export async function resolveBatchProfilesOrThrow(
  userIds: string[],
): Promise<Record<string, ProfileRef>> {
  const key = internalKey();
  if (!key) {
    throw new IdentityApiError(
      503,
      "unavailable",
      "IDENTITY_INTERNAL_KEY not configured",
    );
  }
  return resolveBatchProfiles(userIds);
}
