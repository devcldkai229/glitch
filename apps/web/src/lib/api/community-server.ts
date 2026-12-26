/**
 * Server-only Community upstream calls for BFF (fetch + COMMUNITY_INTERNAL_URL).
 * Do not import from client components.
 */

import { IdentityApiError } from "@/lib/api/errors";
import type {
  ChannelTreeDto,
  CommunityHeaderDto,
  CursorListDto,
  JoinRequestItemDto,
  MemberListItemDto,
  MyPermissionsDto,
} from "@/lib/api/community-types";
import { communityUrl } from "@/lib/community-url";

const DEFAULT_MS = 8_000;

async function communityFetch<T>(
  accessToken: string,
  servicePath: string,
  init?: RequestInit & { timeoutMs?: number },
): Promise<T> {
  const timeoutMs = init?.timeoutMs ?? DEFAULT_MS;
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), timeoutMs);
  try {
    const res = await fetch(communityUrl(servicePath), {
      ...init,
      signal: ctrl.signal,
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${accessToken}`,
        ...(init?.headers ?? {}),
      },
      cache: "no-store",
    });
    if (!res.ok) {
      let code = "http_error";
      let message = res.statusText || "Request failed";
      try {
        const body = (await res.json()) as { error?: string; message?: string };
        if (body.error) code = body.error;
        if (body.message) message = body.message;
      } catch {
        /* ignore */
      }
      throw new IdentityApiError(res.status, code, message);
    }
    if (res.status === 204) {
      return undefined as T;
    }
    return (await res.json()) as T;
  } catch (err) {
    if (err instanceof IdentityApiError) throw err;
    if (err instanceof Error && err.name === "AbortError") {
      throw new IdentityApiError(504, "timeout", "Community upstream timeout");
    }
    throw new IdentityApiError(
      0,
      "network_error",
      err instanceof Error ? err.message : "Network error",
    );
  } finally {
    clearTimeout(timer);
  }
}

export function fetchCommunityHeader(accessToken: string, idOrSlug: string) {
  return communityFetch<CommunityHeaderDto>(
    accessToken,
    `/v1/communities/${encodeURIComponent(idOrSlug)}`,
  );
}

/** #20 pending join requests (owner / MANAGE_MEMBERS only; Community enforces it). */
export function fetchJoinRequests(accessToken: string, communityId: string, opts?: { limit?: number; cursor?: string }) {
  const q = new URLSearchParams();
  if (opts?.limit) q.set("limit", String(opts.limit));
  if (opts?.cursor) q.set("cursor", opts.cursor);
  const qs = q.toString();
  return communityFetch<CursorListDto<JoinRequestItemDto>>(
    accessToken,
    `/v1/communities/${encodeURIComponent(communityId)}/join-requests${qs ? `?${qs}` : ""}`,
  );
}

/** #2 the caller's communities (newest membership first). */
export function fetchMyCommunities(accessToken: string, limit = 50) {
  return communityFetch<CursorListDto<{ id: string; slug: string; name: string; member_count: number }>>(
    accessToken,
    `/v1/me/communities?limit=${limit}`,
  );
}

/** One member's card in a community; Community answers 404 unless the caller is a member. */
export function fetchMemberCard(accessToken: string, communityId: string, userId: string) {
  return communityFetch<{ user_id: string; status: string; joined_at: string | null }>(
    accessToken,
    `/v1/communities/${encodeURIComponent(communityId)}/members/${encodeURIComponent(userId)}`,
  );
}

export function fetchMyPermissions(accessToken: string, communityId: string) {
  return communityFetch<MyPermissionsDto>(
    accessToken,
    `/v1/communities/${encodeURIComponent(communityId)}/me/permissions`,
  );
}

export function fetchChannelTree(accessToken: string, communityId: string) {
  return communityFetch<ChannelTreeDto>(
    accessToken,
    `/v1/communities/${encodeURIComponent(communityId)}/channels`,
  );
}

export function fetchMembers(
  accessToken: string,
  communityId: string,
  opts?: { limit?: number; cursor?: string },
) {
  const q = new URLSearchParams();
  if (opts?.limit) q.set("limit", String(opts.limit));
  if (opts?.cursor) q.set("cursor", opts.cursor);
  const qs = q.toString();
  return communityFetch<CursorListDto<MemberListItemDto>>(
    accessToken,
    `/v1/communities/${encodeURIComponent(communityId)}/members${qs ? `?${qs}` : ""}`,
  );
}
