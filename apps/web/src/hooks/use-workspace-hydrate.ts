"use client";

import { useQuery } from "@tanstack/react-query";

import type { WorkspaceHydrateResponse } from "@/lib/community/workspace-hydrate";

async function fetchHydrate(idOrSlug: string): Promise<WorkspaceHydrateResponse> {
  const res = await fetch(
    `/api/community/workspaces/${encodeURIComponent(idOrSlug)}`,
    { credentials: "same-origin", cache: "no-store" },
  );
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as {
      message?: string;
      error?: string;
    };
    throw new Error(body.message || body.error || `hydrate failed (${res.status})`);
  }
  return res.json() as Promise<WorkspaceHydrateResponse>;
}

export function workspaceHydrateQueryKey(idOrSlug: string) {
  return ["community", "workspace", idOrSlug] as const;
}

export function useWorkspaceHydrate(idOrSlug: string, enabled: boolean) {
  return useQuery({
    queryKey: workspaceHydrateQueryKey(idOrSlug),
    queryFn: () => fetchHydrate(idOrSlug),
    enabled: enabled && Boolean(idOrSlug),
    staleTime: 30_000,
    retry: 1,
  });
}
