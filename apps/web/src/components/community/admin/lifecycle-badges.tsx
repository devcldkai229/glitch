"use client";

import { useQuery } from "@tanstack/react-query";

import { StatusBadge } from "@/components/community/status-badge";
import type { CommunityLifecycleState } from "@/data/community/types";
import { useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { useT } from "@/i18n/provider";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityHeaderToAdminMeta } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";

/** Shows ARCHIVED / DELETING for the community; nothing while it is active. */
export function LifecycleBadges({ communityId }: { communityId: string }) {
  const { accessToken } = useCommunityAccessToken();
  const q = useQuery({
    queryKey: [...communityQueryKeys.workspace(communityId), "header"],
    queryFn: () => getCommunityClient().getHeader(accessToken!, communityId),
    enabled: Boolean(accessToken),
    staleTime: 60_000,
  });
  if (!q.data) return null;
  return <LifecycleStateBadge state={communityHeaderToAdminMeta(q.data).lifecycleState} />;
}

export function LifecycleStateBadge({ state }: { state: CommunityLifecycleState }) {
  const t = useT();
  if (state === "ACTIVE") return null;
  if (state === "ARCHIVED") return <StatusBadge tone="warn">{t("communityPage.archived")}</StatusBadge>;
  return <StatusBadge tone="danger">{t("communityPage.deleting")}</StatusBadge>;
}
