"use client";

import { useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import {
  canKickMembers,
  canModerateMembers,
  canBanMembers,
} from "@/lib/community/permissions";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function ModerationPanel({ community }: { community: CommunityWorld }) {
  const { live, accessToken, can } = useLiveCommunityGate();
  if (live) {
    return (
      <LiveModeration
        community={community}
        accessToken={accessToken}
        canKick={can("KICK_MEMBERS")}
        canModerate={can("MODERATE_MEMBERS")}
        canBan={can("BAN_MEMBERS")}
      />
    );
  }
  return <FixtureModeration community={community} />;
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
  const queryClient = useQueryClient();
  const canAct = canKick || canModerate || canBan;
  const [userId, setUserId] = useState("");
  const [banReason, setBanReason] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const membersQ = useQuery({
    queryKey: communityQueryKeys.members(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().listMembers(accessToken, community.id, {
        limit: 100,
      });
    },
    enabled: Boolean(accessToken) && canAct,
  });

  const members = useMemo(() => membersQ.data?.items ?? [], [membersQ.data]);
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
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Action failed.");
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
      setNotice("Member kicked.");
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
      setNotice("Member timed out for 24h.");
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
      setNotice("Member banned.");
    });
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        Sign in for moderation actions.
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Moderation
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        Live kick / mute (#17 via #14 version) / ban (#21).
      </p>
      {!canAct ? (
        <p className="mt-6 text-sm text-glitch-muted">
          Requires MODERATE_MEMBERS, KICK_MEMBERS, or BAN_MEMBERS.
        </p>
      ) : membersQ.isLoading ? (
        <p className="mt-6 text-sm text-glitch-muted">Loading members…</p>
      ) : (
        <div className="mt-6 space-y-4">
          <label className="grid gap-1 text-xs text-glitch-muted">
            Member
            <select
              className="h-9 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
              value={selected}
              onChange={(e) => setUserId(e.target.value)}
            >
              {members.map((m) => (
                <option key={m.user_id} value={m.user_id}>
                  {m.nickname || m.user_id.slice(0, 8)}
                </option>
              ))}
            </select>
          </label>
          {canBan ? (
            <Input
              value={banReason}
              onChange={(e) => setBanReason(e.target.value)}
              placeholder="Ban reason (optional)"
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
                Timeout 24h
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
                Kick
              </Button>
            ) : null}
            {canBan ? (
              <Button
                type="button"
                variant="destructive"
                disabled={busy || !selected}
                onClick={() => void onBan()}
              >
                Ban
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
    </div>
  );
}

function FixtureModeration({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensureBundle = useCommunityPeopleStore((s) => s.ensureBundle);
  const timeoutMember = useCommunityPeopleStore((s) => s.timeoutMember);
  const kickMember = useCommunityPeopleStore((s) => s.kickMember);
  const lastNotice = useCommunityPeopleStore((s) => s.lastNotice);
  const bundle = ensureBundle(community.id);
  const [memberId, setMemberId] = useState(
    bundle.members.find((m) => m.status === "ACTIVE" && !m.isOwner)?.id ?? "",
  );
  const actorIsOwner = persona === "owner";

  const canAct =
    canModerateMembers(persona) ||
    canKickMembers(persona) ||
    canBanMembers(persona) ||
    actorIsOwner;

  return (
    <div className="mx-auto max-w-xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Moderation
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        Timeout and kick for active non-owner members. Owner is protected. Ban
        list lives under Settings → Bans.
      </p>
      {!canAct ? (
        <p className="mt-6 text-sm text-glitch-muted">
          Requires MODERATE_MEMBERS or KICK_MEMBERS.
        </p>
      ) : (
        <div className="mt-6 space-y-4">
          <label className="grid gap-1 text-xs text-glitch-muted">
            Member
            <select
              className="h-9 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
              value={memberId}
              onChange={(e) => setMemberId(e.target.value)}
            >
              {bundle.members
                .filter((m) => m.status === "ACTIVE")
                .map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.displayName}
                    {m.isOwner ? " (owner)" : ""}
                  </option>
                ))}
            </select>
          </label>
          <div className="flex flex-wrap gap-2">
            {canModerateMembers(persona) || actorIsOwner ? (
              <Button
                type="button"
                variant="outline"
                className="border-glitch-border"
                onClick={() => {
                  const until = new Date(
                    Date.now() + 24 * 60 * 60 * 1000,
                  ).toISOString();
                  timeoutMember(community.id, memberId, until, actorIsOwner);
                }}
              >
                Timeout 24h
              </Button>
            ) : null}
            {canKickMembers(persona) || actorIsOwner ? (
              <Button
                type="button"
                variant="outline"
                className="border-glitch-border"
                onClick={() =>
                  kickMember(community.id, memberId, actorIsOwner)
                }
              >
                Kick
              </Button>
            ) : null}
          </div>
          {lastNotice ? (
            <p className="text-xs text-glitch-muted" role="status">
              {lastNotice}
            </p>
          ) : null}
        </div>
      )}
    </div>
  );
}
