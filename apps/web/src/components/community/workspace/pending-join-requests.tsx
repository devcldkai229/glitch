"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { UserPlus } from "lucide-react";

import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { useT } from "@/i18n/provider";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityQueryKeys } from "@/lib/community/query-keys";

/**
 * "N people want to join" in the community sidebar, only for members who can
 * approve (owner / MANAGE_MEMBERS; the service enforces it again). Shares the
 * join-requests query with the review page, so approving there updates this.
 */
export function PendingJoinRequests({ community }: { community: CommunityWorld }) {
  const { accessToken, can } = useLiveCommunityGate();
  const t = useT();
  const allowed = can("MANAGE_MEMBERS");
  const q = useQuery({
    queryKey: communityQueryKeys.joinRequests(community.id),
    queryFn: () => getCommunityClient().listJoinRequests(accessToken ?? "", community.id, { limit: 50 }),
    enabled: Boolean(accessToken) && allowed,
    staleTime: 30_000,
    refetchInterval: 60_000,
  });
  const n = q.data?.items.length ?? 0;
  if (!allowed || n === 0) return null;
  const label = q.data?.next_cursor ? "50+" : String(n);
  return (
    <Link
      href={`/app/communities/${community.slug}/settings/join-requests`}
      className="mx-2 mb-2 flex items-center gap-2.5 rounded-lg bg-glitch-mention/10 px-2.5 py-2 text-[13px] ring-1 ring-glitch-mention/30 transition-colors outline-none hover:bg-glitch-mention/15 focus-visible:ring-2 focus-visible:ring-glitch-accent"
    >
      <span className="grid size-7 shrink-0 place-items-center rounded-md bg-glitch-mention/20 text-glitch-mention">
        <UserPlus className="size-4" aria-hidden />
      </span>
      <span className="min-w-0 flex-1">
        <span className="block font-semibold text-glitch-text">{t("workspace.joinRequests", { count: n, n: label })}</span>
        <span className="block text-[11px] text-glitch-muted">{t("workspace.joinRequestsHint")}</span>
      </span>
    </Link>
  );
}
