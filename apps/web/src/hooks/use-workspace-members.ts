"use client";

import { useQuery } from "@tanstack/react-query";

import type { WorkspaceMembersResponse } from "@/lib/community/workspace-hydrate";

async function fetchMembers(
  idOrSlug: string,
  cursor?: string,
): Promise<WorkspaceMembersResponse> {
  const q = new URLSearchParams();
  q.set("limit", "50");
  if (cursor) q.set("cursor", cursor);
  const res = await fetch(
    `/api/community/workspaces/${encodeURIComponent(idOrSlug)}/members?${q}`,
    { credentials: "same-origin", cache: "no-store" },
  );
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as {
      message?: string;
      error?: string;
    };
    throw new Error(body.message || body.error || `members failed (${res.status})`);
  }
  return res.json() as Promise<WorkspaceMembersResponse>;
}

/**
 * BFF members page (with profiles). Distinct from communityQueryKeys.members,
 * which caches the raw Community list: the two shapes must never share a key.
 */
export function workspaceMembersQueryKey(idOrSlug: string) {
  return ["community", "members-bff", idOrSlug] as const;
}

export function useWorkspaceMembers(idOrSlug: string, enabled: boolean) {
  return useQuery({
    queryKey: workspaceMembersQueryKey(idOrSlug),
    queryFn: () => fetchMembers(idOrSlug),
    enabled: enabled && Boolean(idOrSlug),
    staleTime: 30_000,
    retry: 1,
  });
}
