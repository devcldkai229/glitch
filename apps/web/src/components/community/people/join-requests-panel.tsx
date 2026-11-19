"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Inbox } from "lucide-react";

import { Button } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import { joinRequestItemToView } from "@/lib/community/mappers";
import { canManageMembersBit } from "@/lib/community/permissions";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { ListSkeleton } from "@/components/common/states";

export function JoinRequestsPanel({ community }: { community: CommunityWorld }) {
  const { live, accessToken, can } = useLiveCommunityGate();
  if (live) {
    return (
      <LiveJoinRequests
        community={community}
        accessToken={accessToken}
        allowed={can("MANAGE_MEMBERS")}
      />
    );
  }
  return <FixtureJoinRequests community={community} />;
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
  const queryClient = useQueryClient();
  const [notice, setNotice] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const q = useQuery({
    queryKey: communityQueryKeys.joinRequests(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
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
        setNotice("Join request approved.");
      } else {
        await client.rejectJoinRequest(accessToken, community.id, userId);
        setNotice("Join request rejected.");
      }
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.joinRequests(community.id),
      });
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.members(community.id),
      });
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Action failed.");
    } finally {
      setBusyId(null);
    }
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-2xl px-4 py-6 text-sm text-glitch-muted">
        Sign in to manage join requests.
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Join requests
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        Live queue from Community #18–19.
      </p>

      {!allowed ? (
        <p className="mt-6 text-sm text-glitch-muted">Requires MANAGE_MEMBERS.</p>
      ) : q.isLoading ? (
        <ListSkeleton rows={4} />
      ) : q.isError ? (
        <p className="mt-6 text-sm text-glitch-muted">
          {q.error instanceof Error ? q.error.message : "Failed to load."}
        </p>
      ) : pending.length === 0 ? (
        <div className="mt-12 flex flex-col items-center text-center">
          <Inbox className="mb-3 size-10 text-glitch-muted/70" aria-hidden />
          <p className="font-display text-lg text-glitch-text">All clear</p>
          <p className="mt-1 max-w-sm text-sm text-glitch-muted">
            No pending join requests.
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
                  @{j.handle} · {new Date(j.submittedAt).toLocaleString()}
                </p>
              </div>
              <div className="flex gap-2">
                <Button
                  type="button"
                  size="sm"
                  disabled={busyId === j.id}
                  onClick={() => void resolve(j.id, "approve")}
                >
                  Approve
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  className="border-glitch-border"
                  disabled={busyId === j.id}
                  onClick={() => void resolve(j.id, "reject")}
                >
                  Reject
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

function FixtureJoinRequests({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensureBundle = useCommunityPeopleStore((s) => s.ensureBundle);
  const approveJoin = useCommunityPeopleStore((s) => s.approveJoin);
  const rejectJoin = useCommunityPeopleStore((s) => s.rejectJoin);
  const bundle = ensureBundle(community.id);
  const pending = bundle.joinRequests.filter((j) => j.status === "PENDING");
  const allowed = canManageMembersBit(persona) || persona === "owner";

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Join requests
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        {community.joinPolicy === "APPROVAL"
          ? "Local preview queue for APPROVAL communities."
          : "This community does not use APPROVAL join policy — queue stays empty."}
      </p>

      {!allowed ? (
        <p className="mt-6 text-sm text-glitch-muted">
          Requires MANAGE_MEMBERS. Switch persona to Owner or Moderator (Orbit).
        </p>
      ) : null}

      {pending.length === 0 ? (
        <div className="mt-12 flex flex-col items-center text-center">
          <Inbox className="mb-3 size-10 text-glitch-muted/70" aria-hidden />
          <p className="font-display text-lg text-glitch-text">All clear</p>
          <p className="mt-1 max-w-sm text-sm text-glitch-muted">
            No pending requests in this preview. Try Orbit AI for sample applicants.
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
                  @{j.handle} · {new Date(j.submittedAt).toLocaleString()}
                </p>
              </div>
              {allowed ? (
                <div className="flex gap-2">
                  <Button
                    type="button"
                    size="sm"
                    onClick={() => approveJoin(community.id, j.id)}
                  >
                    Approve
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="border-glitch-border"
                    onClick={() => rejectJoin(community.id, j.id)}
                  >
                    Reject
                  </Button>
                </div>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
