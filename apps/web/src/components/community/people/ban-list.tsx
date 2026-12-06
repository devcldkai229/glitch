"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { StatusBadge } from "@/components/community/status-badge";
import { Button } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { getCommunityClient } from "@/lib/community/community-client";
import { banRecordToView } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { ListSkeleton } from "@/components/common/states";
import { useT } from "@/i18n/provider";

export function BanList({ community }: { community: CommunityWorld }) {
  const { accessToken, can } = useLiveCommunityGate();
  return (
    <LiveBanList
      community={community}
      accessToken={accessToken}
      allowed={can("BAN_MEMBERS")}
    />
  );
}

function LiveBanList({
  community,
  accessToken,
  allowed,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
  allowed: boolean;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const [notice, setNotice] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const q = useQuery({
    queryKey: communityQueryKeys.bans(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().listBans(accessToken, community.id, {
        limit: 50,
      });
    },
    enabled: Boolean(accessToken) && allowed,
  });

  const bans = (q.data?.items ?? []).map((row) =>
    banRecordToView(row, community.id),
  );
  const active = bans.filter((b) => b.status === "ACTIVE");
  const history = bans.filter((b) => b.status !== "ACTIVE");

  async function onUnban(userId: string) {
    if (!accessToken) return;
    setBusyId(userId);
    setNotice(null);
    try {
      await getCommunityClient().unbanMember(accessToken, community.id, userId);
      setNotice(t("bans.unbanned"));
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.bans(community.id),
      });
    } catch {
      setNotice(t("bans.unbanFailed"));
    } finally {
      setBusyId(null);
    }
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-2xl px-4 py-6 text-sm text-glitch-muted">
        {t("bans.signIn")}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        {t("bans.title")}
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        {t("bans.subtitle")}
      </p>
      {!allowed ? (
        <p className="mt-6 text-sm text-glitch-muted">{t("bans.noAccess")}</p>
      ) : q.isLoading ? (
        <ListSkeleton rows={4} />
      ) : q.isError ? (
        <p className="mt-6 text-sm text-glitch-muted">
          {q.error instanceof Error ? q.error.message : t("bans.loadFailed")}
        </p>
      ) : (
        <>
          <section className="mt-8">
            <h2 className="font-display text-sm font-semibold text-glitch-text">
              {t("bans.active")}
            </h2>
            <ul className="mt-3 space-y-2">
              {active.map((b) => (
                <li
                  key={b.id}
                  className="flex flex-wrap items-center gap-2 rounded-xl border border-glitch-border/70 px-3 py-2.5"
                >
                  <div className="min-w-0 flex-1">
                    <p className="font-medium text-glitch-text">
                      {b.displayName}{" "}
                      <span className="text-glitch-muted">@{b.handle}</span>
                    </p>
                    <p className="text-xs text-glitch-muted">{b.reason}</p>
                  </div>
                  <StatusBadge tone="danger">{t("bans.status.ACTIVE")}</StatusBadge>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="border-glitch-border"
                    disabled={busyId === b.userId}
                    onClick={() => void onUnban(b.userId)}
                  >
                    {t("bans.unban")}
                  </Button>
                </li>
              ))}
              {active.length === 0 ? (
                <li className="text-sm text-glitch-muted">{t("bans.noActive")}</li>
              ) : null}
            </ul>
          </section>
          <section className="mt-8">
            <h2 className="font-display text-sm font-semibold text-glitch-text">
              {t("bans.history")}
            </h2>
            <ul className="mt-3 space-y-2">
              {history.map((b) => (
                <li
                  key={b.id}
                  className="rounded-xl border border-glitch-border/50 px-3 py-2 text-sm"
                >
                  <span className="text-glitch-text">{b.displayName}</span>
                  <StatusBadge className="ml-2">{t(`bans.status.${b.status}`)}</StatusBadge>
                  <p className="text-xs text-glitch-muted">{b.reason}</p>
                </li>
              ))}
              {history.length === 0 ? (
                <li className="text-sm text-glitch-muted">{t("bans.noHistory")}</li>
              ) : null}
            </ul>
          </section>
          {notice ? (
            <p className="mt-4 text-xs text-glitch-muted" role="status">
              {notice}
            </p>
          ) : null}
        </>
      )}
    </div>
  );
}

