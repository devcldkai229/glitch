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

export function workspaceMembersQueryKey(idOrSlug: string) {
  return ["community", "members", idOrSlug] as const;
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
