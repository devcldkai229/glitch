"use client";

import { useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useWorkspaceMembers } from "@/hooks/use-workspace-members";

import { UserCog } from "lucide-react";

import { ReportsQueue } from "@/components/community/people/reports-queue";
import { AutoModerationSettings } from "@/components/moderation/auto-moderation-settings";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useT } from "@/i18n/provider";

export function ModerationPanel({ community }: { community: CommunityWorld }) {
  const { accessToken, can } = useLiveCommunityGate();
  const t = useT();
  return (
    <div className="mx-auto max-w-4xl space-y-6 px-4 py-6 sm:px-6">
      <header>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">{t("moderation.title")}</h1>
        <p className="mt-1.5 text-sm text-glitch-muted">{t("moderation.pageSubtitle")}</p>
      </header>
      {/* Messaging decides per channel who moderates (MANAGE_MESSAGES). */}
      <ReportsQueue community={community} />
      {can("MANAGE_COMMUNITY") ? <AutoModerationSettings community={community} /> : null}
      <LiveModeration
        community={community}
        accessToken={accessToken}
        canKick={can("KICK_MEMBERS")}
        canModerate={can("MODERATE_MEMBERS")}
        canBan={can("BAN_MEMBERS")}
      />
    </div>
  );
}

function LiveModeration({
  community,
  accessToken,
  canKick,
  canModerate,
  canBan,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
  canKick: boolean;
  canModerate: boolean;
  canBan: boolean;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const canAct = canKick || canModerate || canBan;
  const [userId, setUserId] = useState("");
  const [banReason, setBanReason] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const membersQ = useQuery({
    queryKey: communityQueryKeys.members(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().listMembers(accessToken, community.id, {
        limit: 100,
      });
    },
    enabled: Boolean(accessToken) && canAct,
  });

  const members = useMemo(() => membersQ.data?.items ?? [], [membersQ.data]);
  // Display names via the BFF (Identity resolve, server-side); ids stay the values.
  const namesQ = useWorkspaceMembers(community.slug, true);
  const nameOf = (id: string) => namesQ.data?.items.find((m) => m.id === id)?.displayName;

  const selected = userId || members[0]?.user_id || "";

  async function withBusy(fn: () => Promise<void>) {
    if (!accessToken || !selected) return;
    setBusy(true);
    setNotice(null);
    try {
      await fn();
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.members(community.id),
      });
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.bans(community.id),
      });
    } catch {
      setNotice(t("moderation.failed"));
    } finally {
      setBusy(false);
    }
  }

  async function onKick() {
    await withBusy(async () => {
      await getCommunityClient().kickMember(
        accessToken!,
        community.id,
        selected,
      );
      setNotice(t("moderation.kicked"));
    });
  }

  async function onTimeout() {
    await withBusy(async () => {
      const card = await getCommunityClient().getMember(
        accessToken!,
        community.id,
        selected,
      );
      const until = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
      await getCommunityClient().patchMember(
        accessToken!,
        community.id,
        selected,
        { version: card.version, muted_until: until },
      );
      setNotice(t("moderation.timedOut"));
    });
  }

  async function onBan() {
    await withBusy(async () => {
      await getCommunityClient().banMember(
        accessToken!,
        community.id,
        selected,
        { reason: banReason.trim() || null },
      );
      setBanReason("");
      setNotice(t("moderation.banned"));
    });
  }

  if (!accessToken) {
    return <p className="text-sm text-glitch-muted">{t("moderation.signIn")}</p>;
  }

  return (
    <section className="rounded-2xl border border-glitch-border bg-glitch-surface/40 p-4 sm:p-5" data-testid="member-actions">
      <h2 className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
        <UserCog className="size-4 text-glitch-accent" aria-hidden />
        {t("moderation.membersTitle")}
      </h2>
      <p className="mt-1 text-sm text-glitch-muted">{t("moderation.subtitle")}</p>
      {!canAct ? (
        <p className="mt-6 text-sm text-glitch-muted">
          {t("moderation.noAccess")}
        </p>
      ) : membersQ.isLoading ? (
        <p className="mt-6 text-sm text-glitch-muted">{t("moderation.loading")}</p>
      ) : (
        <div className="mt-5 grid max-w-xl gap-4">
          <label className="grid gap-1 text-xs text-glitch-muted">
            {t("moderation.member")}
            <select
              className="h-9 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
              value={selected}
              onChange={(e) => setUserId(e.target.value)}
            >
              {members.map((m) => (
                <option key={m.user_id} value={m.user_id}>
                  {m.nickname || nameOf(m.user_id) || m.user_id.slice(0, 8)}
                </option>
              ))}
            </select>
          </label>
          {canBan ? (
            <Input
              value={banReason}
              onChange={(e) => setBanReason(e.target.value)}
              placeholder={t("moderation.banReason")}
              className="border-glitch-border"
            />
          ) : null}
          <div className="flex flex-wrap gap-2">
            {canModerate ? (
              <Button
                type="button"
                variant="outline"
                className="border-glitch-border"
                disabled={busy || !selected}
                onClick={() => void onTimeout()}
              >
                {t("moderation.timeout24")}
              </Button>
            ) : null}
            {canKick ? (
              <Button
                type="button"
                variant="outline"
                className="border-glitch-border"
                disabled={busy || !selected}
                onClick={() => void onKick()}
              >
                {t("moderation.kick")}
              </Button>
            ) : null}
            {canBan ? (
              <Button
                type="button"
                variant="destructive"
                disabled={busy || !selected}
                onClick={() => void onBan()}
              >
                {t("moderation.ban")}
              </Button>
            ) : null}
          </div>
          {notice ? (
            <p className="text-xs text-glitch-muted" role="status">
              {notice}
            </p>
          ) : null}
        </div>
      )}
    </section>
  );
}

