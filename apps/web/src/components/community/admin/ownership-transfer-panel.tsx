"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { StatusBadge } from "@/components/community/status-badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { CommunityWorld } from "@/data/community/types";
import { newIdempotencyKey } from "@/hooks/use-community-access-token";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { workspaceHydrateQueryKey } from "@/hooks/use-workspace-hydrate";
import { IdentityApiError } from "@/lib/api/errors";
import { reauthForSensitiveAction } from "@/lib/auth/reauth-sensitive";
import { getCommunityClient } from "@/lib/community/community-client";
import { findPendingTransfer } from "@/lib/community/ownership";
import {
  createOwnershipBodyFromView,
  ownershipTransferToView,
} from "@/lib/community/mappers";
import {
  actorLabelForPersona,
  actorMemberForPersona,
} from "@/lib/community/persona-actor";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useCommunityAdminStore } from "@/stores/community-admin-store";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { ListSkeleton } from "@/components/common/states";

export function OwnershipTransferPanel({
  community,
}: {
  community: CommunityWorld;
}) {
  const { live, accessToken } = useLiveCommunityGate();
  if (live) {
    return <LiveOwnership community={community} accessToken={accessToken} />;
  }
  return <FixtureOwnership community={community} />;
}

function LiveOwnership({
  community,
  accessToken,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
}) {
  const queryClient = useQueryClient();
  const [proposeOpen, setProposeOpen] = useState(false);
  const [toUserId, setToUserId] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [needsReauth, setNeedsReauth] = useState(false);

  const headerQ = useQuery({
    queryKey: [...communityQueryKeys.workspace(community.id), "header"],
    queryFn: () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().getHeader(accessToken, community.id);
    },
    enabled: Boolean(accessToken),
  });

  const pendingQ = useQuery({
    queryKey: communityQueryKeys.ownership(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().getPendingOwnershipTransfer(
        accessToken,
        community.id,
      );
    },
    enabled: Boolean(accessToken),
  });

  const membersQ = useQuery({
    queryKey: communityQueryKeys.members(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().listMembers(accessToken, community.id, {
        limit: 100,
      });
    },
    enabled: Boolean(accessToken),
  });

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        Sign in for ownership transfer.
      </div>
    );
  }

  const header = headerQ.data;
  const isOwner = Boolean(header?.is_owner);
  const pending = pendingQ.data
    ? ownershipTransferToView(pendingQ.data)
    : null;
  const members = membersQ.data?.items ?? [];
  const recipients = members.filter((m) => m.user_id !== header?.owner_user_id);

  async function invalidate() {
    void queryClient.invalidateQueries({
      queryKey: communityQueryKeys.ownership(community.id),
    });
    void queryClient.invalidateQueries({
      queryKey: workspaceHydrateQueryKey(community.slug),
    });
    void queryClient.invalidateQueries({
      queryKey: communityQueryKeys.workspace(community.id),
    });
    await Promise.all([pendingQ.refetch(), headerQ.refetch()]);
  }

  async function onPropose() {
    if (!accessToken || !toUserId) return;
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().createOwnershipTransfer(
        accessToken,
        community.id,
        createOwnershipBodyFromView(toUserId),
        newIdempotencyKey(),
      );
      setProposeOpen(false);
      setNotice("Transfer proposed.");
      await invalidate();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Propose failed.");
    } finally {
      setBusy(false);
    }
  }

  async function onAccept() {
    if (!accessToken || !pending) return;
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().acceptOwnershipTransfer(
        accessToken,
        pending.id,
      );
      setNotice("Ownership accepted.");
      await invalidate();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      if (e?.status === 403) {
        setNeedsReauth(true);
        setNotice(
          "Accept forbidden (403). Confirm your identity (fresh Cognito login) so auth_time satisfies re-auth, then retry.",
        );
      } else {
        setNeedsReauth(false);
        setNotice(e?.message ?? "Accept failed.");
      }
    } finally {
      setBusy(false);
    }
  }

  async function onCancel() {
    if (!accessToken || !pending) return;
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().cancelOwnershipTransfer(
        accessToken,
        pending.id,
      );
      setNotice("Transfer cancelled.");
      await invalidate();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Cancel failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          Ownership
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          Live #52–55. Accept may require Cognito step-up when auth_time is
          stale.
        </p>
      </div>

      {needsReauth ? (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3">
          <p className="text-sm text-glitch-text">
            Confirm identity to refresh Cognito auth_time, then accept again.
          </p>
          <Button
            type="button"
            size="sm"
            className="mt-2"
            disabled={busy}
            onClick={() => void reauthForSensitiveAction()}
          >
            Confirm identity
          </Button>
        </div>
      ) : null}

      <div className="rounded-xl border border-glitch-border/70 px-4 py-3">
        <p className="text-xs text-glitch-muted">Current owner</p>
        <p className="font-medium text-glitch-text">
          {header?.owner_user_id ?? "…"}
        </p>
      </div>

      {pendingQ.isLoading || headerQ.isLoading ? (
        <ListSkeleton rows={4} />
      ) : pending ? (
        <div className="space-y-3 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-4">
          <div className="flex items-center gap-2">
            <StatusBadge tone="warn">PENDING</StatusBadge>
            <span className="text-sm text-glitch-text">
              → {pending.toUserId}
            </span>
          </div>
          <p className="text-xs text-glitch-muted">
            Expires {new Date(pending.expiresAt).toLocaleString()}.
          </p>
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              size="sm"
              disabled={busy}
              onClick={() => void onAccept()}
            >
              Accept transfer
            </Button>
            {isOwner ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() => void onCancel()}
              >
                Cancel
              </Button>
            ) : null}
          </div>
        </div>
      ) : isOwner ? (
        <Button
          type="button"
          size="sm"
          disabled={busy}
          onClick={() => {
            setToUserId(recipients[0]?.user_id ?? "");
            setProposeOpen(true);
          }}
        >
          Propose transfer
        </Button>
      ) : (
        <p className="text-sm text-glitch-muted">
          Only the owner can propose a transfer.
        </p>
      )}

      {notice ? (
        <p className="text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}

      <Dialog open={proposeOpen} onOpenChange={setProposeOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Propose ownership transfer</DialogTitle>
            <DialogDescription>
              Recipient must be an active member. Ownership flips only on
              accept.
            </DialogDescription>
          </DialogHeader>
          <label className="block space-y-1.5 text-sm">
            <span className="text-xs text-glitch-muted">Recipient</span>
            <select
              value={toUserId}
              onChange={(e) => setToUserId(e.target.value)}
              className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2"
            >
              {recipients.map((m) => (
                <option key={m.user_id} value={m.user_id}>
                  {m.nickname || m.user_id}
                </option>
              ))}
            </select>
          </label>
          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              onClick={() => setProposeOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              disabled={!toUserId || busy}
              onClick={() => void onPropose()}
            >
              Propose
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function FixtureOwnership({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensure = useCommunityAdminStore((s) => s.ensureBundle);
  const propose = useCommunityAdminStore((s) => s.proposeOwnership);
  const accept = useCommunityAdminStore((s) => s.acceptOwnership);
  const cancel = useCommunityAdminStore((s) => s.cancelOwnership);
  const notice = useCommunityAdminStore((s) => s.lastNotice);
  const bundle = useCommunityAdminStore(
    (s) => s.bundles[community.id] ?? ensure(community.id),
  );
  const peopleEnsure = useCommunityPeopleStore((s) => s.ensureBundle);
  const members = useCommunityPeopleStore(
    (s) => s.bundles[community.id]?.members ?? peopleEnsure(community.id).members,
  );

  const [proposeOpen, setProposeOpen] = useState(false);
  const [toUserId, setToUserId] = useState("");

  const actor = actorMemberForPersona(
    persona,
    members,
    bundle.meta.ownerUserId,
  );
  const isOwnerPersona =
    persona === "owner" && actor?.id === bundle.meta.ownerUserId;
  const pending = findPendingTransfer(bundle.transfers);
  const recipients = members.filter(
    (m) =>
      m.status === "ACTIVE" &&
      !m.isOwner &&
      m.id !== bundle.meta.ownerUserId,
  );
  const ownerMember = members.find((m) => m.id === bundle.meta.ownerUserId);
  const pendingRecipient = pending
    ? members.find((m) => m.id === pending.toUserId)
    : undefined;

  const canAccept =
    pending && actor && actor.id === pending.toUserId && persona !== "visitor";
  const canCancel =
    pending &&
    actor &&
    actor.id === pending.fromUserId &&
    persona === "owner";

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          Ownership
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          PENDING → accept by recipient persona / cancel by owner. One pending
          transfer per community.
        </p>
      </div>

      <div className="rounded-xl border border-glitch-border/70 px-4 py-3">
        <p className="text-xs text-glitch-muted">Current owner</p>
        <p className="font-medium text-glitch-text">
          {ownerMember?.displayName ?? bundle.meta.ownerUserId}
        </p>
      </div>

      {pending ? (
        <div className="space-y-3 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-4">
          <div className="flex items-center gap-2">
            <StatusBadge tone="warn">PENDING</StatusBadge>
            <span className="text-sm text-glitch-text">
              → {pendingRecipient?.displayName ?? pending.toUserId}
            </span>
          </div>
          <p className="text-xs text-glitch-muted">
            Expires {new Date(pending.expiresAt).toLocaleString()}. Switch
            persona to the recipient to accept.
          </p>
          <div className="flex flex-wrap gap-2">
            {canAccept ? (
              <Button
                type="button"
                size="sm"
                onClick={() =>
                  accept(
                    community.id,
                    actor!.id,
                    actorLabelForPersona(
                      persona,
                      members,
                      bundle.meta.ownerUserId,
                    ),
                  )
                }
              >
                Accept transfer
              </Button>
            ) : null}
            {canCancel ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() =>
                  cancel(
                    community.id,
                    actor!.id,
                    actorLabelForPersona(
                      persona,
                      members,
                      bundle.meta.ownerUserId,
                    ),
                  )
                }
              >
                Cancel
              </Button>
            ) : null}
            {!canAccept && !canCancel ? (
              <p className="text-xs text-glitch-muted">
                Acting as {persona}
                {actor ? ` (${actor.displayName})` : ""} — not the recipient or
                initiator.
              </p>
            ) : null}
          </div>
        </div>
      ) : isOwnerPersona ? (
        <Button
          type="button"
          size="sm"
          disabled={bundle.meta.lifecycleState === "DELETING"}
          onClick={() => {
            setToUserId(recipients[0]?.id ?? "");
            setProposeOpen(true);
          }}
        >
          Propose transfer
        </Button>
      ) : (
        <p className="text-sm text-glitch-muted">
          Only the owner can propose a transfer. Switch to Owner persona.
        </p>
      )}

      <div>
        <h2 className="text-sm font-medium text-glitch-text">History</h2>
        <ul className="mt-2 space-y-2">
          {bundle.transfers.map((t) => (
            <li
              key={t.id}
              className="flex flex-wrap items-center gap-2 text-sm text-glitch-muted"
            >
              <StatusBadge
                tone={
                  t.state === "ACCEPTED"
                    ? "ok"
                    : t.state === "PENDING"
                      ? "warn"
                      : "neutral"
                }
              >
                {t.state}
              </StatusBadge>
              <span>
                {t.fromUserId} → {t.toUserId}
              </span>
            </li>
          ))}
          {bundle.transfers.length === 0 ? (
            <li className="text-xs text-glitch-muted">No transfers yet.</li>
          ) : null}
        </ul>
      </div>

      {notice ? (
        <p className="text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}

      <Dialog open={proposeOpen} onOpenChange={setProposeOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Propose ownership transfer</DialogTitle>
            <DialogDescription>
              Recipient must be an ACTIVE member. Ownership flips only on
              accept.
            </DialogDescription>
          </DialogHeader>
          <label className="block space-y-1.5 text-sm">
            <span className="text-xs text-glitch-muted">Recipient</span>
            <select
              value={toUserId}
              onChange={(e) => setToUserId(e.target.value)}
              className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2"
            >
              {recipients.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.displayName} (@{m.handle})
                </option>
              ))}
            </select>
          </label>
          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              onClick={() => setProposeOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              disabled={!toUserId}
              onClick={() => {
                const res = propose(
                  community.id,
                  toUserId,
                  actorLabelForPersona(
                    persona,
                    members,
                    bundle.meta.ownerUserId,
                  ),
                );
                if (res.ok) setProposeOpen(false);
              }}
            >
              Propose
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
