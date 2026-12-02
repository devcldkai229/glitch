"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Ban, ShieldCheck } from "lucide-react";

import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { StatusBadge } from "@/components/community/status-badge";
import { Button } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { getCommunityClient } from "@/lib/community/community-client";
import { banRecordToView } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useProfileRefs } from "@/hooks/live/use-engagement";
import { useFormat, useT } from "@/i18n/provider";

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
  const fmt = useFormat();
  const queryClient = useQueryClient();
  const [notice, setNotice] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const q = useQuery({
    queryKey: communityQueryKeys.bans(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().listBans(accessToken, community.id, { limit: 50 });
    },
    enabled: Boolean(accessToken) && allowed,
  });
  const rows = q.data?.items ?? [];
  // Banned people are no longer members: names come from Identity (BFF).
  const names = useProfileRefs(rows.map((r) => r.user_id));
  const bans = rows.map((row) => banRecordToView(row, community.id, names.data)).filter((b) => b.status === "ACTIVE");

  async function onUnban(userId: string) {
    if (!accessToken) return;
    setBusyId(userId);
    setNotice(null);
    try {
      await getCommunityClient().unbanMember(accessToken, community.id, userId);
      setNotice(t("bans.unbanned"));
      void queryClient.invalidateQueries({ queryKey: communityQueryKeys.bans(community.id) });
    } catch {
      setNotice(t("bans.unbanFailed"));
    } finally {
      setBusyId(null);
    }
  }

  if (!accessToken) {
    return <div className="mx-auto max-w-3xl px-4 py-6 text-sm text-glitch-muted">{t("bans.signIn")}</div>;
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl font-semibold text-glitch-text">{t("bans.title")}</h1>
          <p className="mt-1.5 text-sm text-glitch-muted">{t("bans.subtitle")}</p>
        </div>
        {allowed && !q.isPending && !q.isError ? (
          <span className="inline-flex items-center gap-1.5 rounded-full bg-glitch-danger/10 px-3 py-1 text-xs font-semibold text-glitch-danger ring-1 ring-glitch-danger/30">
            <Ban className="size-3.5" aria-hidden />
            {t("bans.count", { n: bans.length })}
          </span>
        ) : null}
      </header>
      <section className="mt-6 rounded-2xl border border-glitch-border bg-glitch-surface/40 p-2 sm:p-3" data-testid="ban-list">
        {!allowed ? (
          <p className="p-4 text-sm text-glitch-muted">{t("bans.noAccess")}</p>
        ) : q.isPending ? (
          <ListSkeleton rows={3} />
        ) : q.isError ? (
          <ErrorState compact description={t("bans.loadFailed")} onRetry={() => void q.refetch()} />
        ) : bans.length === 0 ? (
          <EmptyState compact icon={ShieldCheck} title={t("bans.noActive")} description={t("bans.noActiveBody")} />
        ) : (
          <ul className="divide-y divide-glitch-border/60">
            {bans.map((b) => {
              const ref = names.data?.[b.userId];
              return (
                <li key={b.id} className="flex flex-wrap items-center gap-3 px-2 py-3 sm:px-3" data-testid="ban-row">
                  <UserAvatar name={b.displayName} dicebearSeed={ref?.avatarSeed ?? null} size="md" />
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium text-glitch-text">
                      {b.displayName} {b.handle ? <span className="font-normal text-glitch-muted">@{b.handle}</span> : null}
                    </p>
                    <p className="mt-0.5 text-xs text-glitch-muted">
                      {t("bans.since", { when: fmt.date(b.createdAt) })}
                      {" · "}
                      {b.expiresAt ? t("bans.until", { when: fmt.dateTime(b.expiresAt) }) : t("bans.permanent")}
                    </p>
                    {b.reason ? (
                      <p className="mt-1.5 inline-block rounded-md bg-glitch-surface-2 px-2 py-1 text-xs text-glitch-text/85">{b.reason}</p>
                    ) : null}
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
              );
            })}
          </ul>
        )}
      </section>
      {notice ? (
        <p className="mt-3 text-sm text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}
    </div>
  );
}
