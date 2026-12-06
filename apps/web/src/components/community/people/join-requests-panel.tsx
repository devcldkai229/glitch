"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Inbox } from "lucide-react";

import { Button } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { getCommunityClient } from "@/lib/community/community-client";
import { joinRequestItemToView } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { ListSkeleton } from "@/components/common/states";
import { useFormat, useT } from "@/i18n/provider";

export function JoinRequestsPanel({ community }: { community: CommunityWorld }) {
  const { accessToken, can } = useLiveCommunityGate();
  return (
    <LiveJoinRequests
      community={community}
      accessToken={accessToken}
      allowed={can("MANAGE_MEMBERS")}
    />
  );
}

function LiveJoinRequests({
  community,
  accessToken,
  allowed,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
  allowed: boolean;
}) {
  const t = useT();
  const fmt = useFormat();
  const queryClient = useQueryClient();
  const [notice, setNotice] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const q = useQuery({
    queryKey: communityQueryKeys.joinRequests(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().listJoinRequests(accessToken, community.id, {
        limit: 50,
      });
    },
    enabled: Boolean(accessToken) && allowed,
  });

  const pending = (q.data?.items ?? []).map((row) =>
    joinRequestItemToView(row, community.id),
  );

  async function resolve(userId: string, action: "approve" | "reject") {
    if (!accessToken) return;
    setBusyId(userId);
    setNotice(null);
    try {
      const client = getCommunityClient();
      if (action === "approve") {
        await client.approveJoinRequest(accessToken, community.id, userId);
        setNotice(t("joinRequests.approved"));
      } else {
        await client.rejectJoinRequest(accessToken, community.id, userId);
        setNotice(t("joinRequests.rejected"));
      }
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.joinRequests(community.id),
      });
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.members(community.id),
      });
    } catch {
      setNotice(t("joinRequests.failed"));
    } finally {
      setBusyId(null);
    }
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-2xl px-4 py-6 text-sm text-glitch-muted">
        {t("joinRequests.signIn")}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        {t("joinRequests.title")}
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        {t("joinRequests.subtitle")}
      </p>

      {!allowed ? (
        <p className="mt-6 text-sm text-glitch-muted">{t("joinRequests.noAccess")}</p>
      ) : q.isLoading ? (
        <ListSkeleton rows={4} />
      ) : q.isError ? (
        <p className="mt-6 text-sm text-glitch-muted">
          {q.error instanceof Error ? q.error.message : t("joinRequests.loadFailed")}
        </p>
      ) : pending.length === 0 ? (
        <div className="mt-12 flex flex-col items-center text-center">
          <Inbox className="mb-3 size-10 text-glitch-muted/70" aria-hidden />
          <p className="font-display text-lg text-glitch-text">{t("joinRequests.allClear")}</p>
          <p className="mt-1 max-w-sm text-sm text-glitch-muted">
            {t("joinRequests.empty")}
          </p>
        </div>
      ) : (
        <ul className="mt-6 space-y-3">
          {pending.map((j) => (
            <li
              key={j.id}
              className="flex flex-wrap items-center gap-3 rounded-xl border border-glitch-border/70 px-4 py-3"
            >
              <span className="flex size-9 items-center justify-center rounded-full bg-glitch-surface font-display text-xs">
                {j.lettermark}
              </span>
              <div className="min-w-0 flex-1">
                <p className="font-medium text-glitch-text">{j.displayName}</p>
                <p className="text-xs text-glitch-muted">
                  @{j.handle} · {fmt.dateTime(j.submittedAt)}
                </p>
              </div>
              <div className="flex gap-2">
                <Button
                  type="button"
                  size="sm"
                  disabled={busyId === j.id}
                  onClick={() => void resolve(j.id, "approve")}
                >
                  {t("joinRequests.approve")}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  className="border-glitch-border"
                  disabled={busyId === j.id}
                  onClick={() => void resolve(j.id, "reject")}
                >
                  {t("joinRequests.reject")}
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
      {notice ? (
        <p className="mt-4 text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}
    </div>
  );
}

