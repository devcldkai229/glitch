"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { StatusBadge } from "@/components/community/status-badge";
import { Button } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import { banRecordToView } from "@/lib/community/mappers";
import { canBanMembers } from "@/lib/community/permissions";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { ListSkeleton } from "@/components/common/states";

export function BanList({ community }: { community: CommunityWorld }) {
  const { live, accessToken, can } = useLiveCommunityGate();
  if (live) {
    return (
      <LiveBanList
        community={community}
        accessToken={accessToken}
        allowed={can("BAN_MEMBERS")}
      />
    );
  }
  return <FixtureBanList community={community} />;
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
  const queryClient = useQueryClient();
  const [notice, setNotice] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const q = useQuery({
    queryKey: communityQueryKeys.bans(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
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
      setNotice("User unbanned.");
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.bans(community.id),
      });
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Unban failed.");
    } finally {
      setBusyId(null);
    }
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-2xl px-4 py-6 text-sm text-glitch-muted">
        Sign in to manage bans.
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Bans
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        Live bans from Community #22–24.
      </p>
      {!allowed ? (
        <p className="mt-6 text-sm text-glitch-muted">Requires BAN_MEMBERS.</p>
      ) : q.isLoading ? (
        <ListSkeleton rows={4} />
      ) : q.isError ? (
        <p className="mt-6 text-sm text-glitch-muted">
          {q.error instanceof Error ? q.error.message : "Failed to load."}
        </p>
      ) : (
        <>
          <section className="mt-8">
            <h2 className="font-display text-sm font-semibold text-glitch-text">
              Active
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
                  <StatusBadge tone="danger">ACTIVE</StatusBadge>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="border-glitch-border"
                    disabled={busyId === b.userId}
                    onClick={() => void onUnban(b.userId)}
                  >
                    Unban
                  </Button>
                </li>
              ))}
              {active.length === 0 ? (
                <li className="text-sm text-glitch-muted">No active bans.</li>
              ) : null}
            </ul>
          </section>
          <section className="mt-8">
            <h2 className="font-display text-sm font-semibold text-glitch-text">
              History
            </h2>
            <ul className="mt-3 space-y-2">
              {history.map((b) => (
                <li
                  key={b.id}
                  className="rounded-xl border border-glitch-border/50 px-3 py-2 text-sm"
                >
                  <span className="text-glitch-text">{b.displayName}</span>
                  <StatusBadge className="ml-2">{b.status}</StatusBadge>
                  <p className="text-xs text-glitch-muted">{b.reason}</p>
                </li>
              ))}
              {history.length === 0 ? (
                <li className="text-sm text-glitch-muted">No history yet.</li>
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

function FixtureBanList({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensureBundle = useCommunityPeopleStore((s) => s.ensureBundle);
  const unbanUser = useCommunityPeopleStore((s) => s.unbanUser);
  const lastNotice = useCommunityPeopleStore((s) => s.lastNotice);
  const bundle = ensureBundle(community.id);
  const allowed = canBanMembers(persona) || persona === "owner";
  const active = bundle.bans.filter((b) => b.status === "ACTIVE");
  const history = bundle.bans.filter((b) => b.status !== "ACTIVE");

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Bans
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        Active bans and history. Unban sets membership to LEFT — they must join
        again.
      </p>
      {!allowed ? (
        <p className="mt-6 text-sm text-glitch-muted">Requires BAN_MEMBERS.</p>
      ) : (
        <>
          <section className="mt-8">
            <h2 className="font-display text-sm font-semibold text-glitch-text">
              Active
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
                  <StatusBadge tone="danger">ACTIVE</StatusBadge>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="border-glitch-border"
                    onClick={() => unbanUser(community.id, b.id)}
                  >
                    Unban
                  </Button>
                </li>
              ))}
              {active.length === 0 ? (
                <li className="text-sm text-glitch-muted">No active bans.</li>
              ) : null}
            </ul>
          </section>
          <section className="mt-8">
            <h2 className="font-display text-sm font-semibold text-glitch-text">
              History
            </h2>
            <ul className="mt-3 space-y-2">
              {history.map((b) => (
                <li
                  key={b.id}
                  className="rounded-xl border border-glitch-border/50 px-3 py-2 text-sm"
                >
                  <span className="text-glitch-text">{b.displayName}</span>
                  <StatusBadge className="ml-2">{b.status}</StatusBadge>
                  <p className="text-xs text-glitch-muted">{b.reason}</p>
                </li>
              ))}
              {history.length === 0 ? (
                <li className="text-sm text-glitch-muted">No history yet.</li>
              ) : null}
            </ul>
          </section>
          {lastNotice ? (
            <p className="mt-4 text-xs text-glitch-muted" role="status">
              {lastNotice}
            </p>
          ) : null}
        </>
      )}
    </div>
  );
}
