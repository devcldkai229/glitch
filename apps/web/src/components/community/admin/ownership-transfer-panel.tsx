"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useWorkspaceMembers } from "@/hooks/use-workspace-members";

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
import { createOwnershipBodyFromView, ownershipTransferToView } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { ListSkeleton } from "@/components/common/states";
import { useFormat, useT } from "@/i18n/provider";

export function OwnershipTransferPanel({
  community,
}: {
  community: CommunityWorld;
}) {
  const { accessToken } = useLiveCommunityGate();
  return <LiveOwnership community={community} accessToken={accessToken} />;
}

function LiveOwnership({
  community,
  accessToken,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
}) {
  const t = useT();
  const fmt = useFormat();
  const queryClient = useQueryClient();
  const [proposeOpen, setProposeOpen] = useState(false);
  const [toUserId, setToUserId] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [needsReauth, setNeedsReauth] = useState(false);

  const headerQ = useQuery({
    queryKey: [...communityQueryKeys.workspace(community.id), "header"],
    queryFn: () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().getHeader(accessToken, community.id);
    },
    enabled: Boolean(accessToken),
  });

  const pendingQ = useQuery({
    queryKey: communityQueryKeys.ownership(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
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
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().listMembers(accessToken, community.id, {
        limit: 100,
      });
    },
    enabled: Boolean(accessToken),
  });

  // Display names via the BFF (Identity resolve, server-side); ids stay the values.
  const namesQ = useWorkspaceMembers(community.slug, true);
  if (!accessToken) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {t("ownership.signIn")}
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
  const nameOf = (id: string) => namesQ.data?.items.find((m) => m.id === id)?.displayName;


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
      setNotice(t("ownership.proposed"));
      await invalidate();
    } catch {
      setNotice(t("ownership.proposeFailed"));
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
      setNotice(t("ownership.accepted"));
      await invalidate();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      if (e?.status === 403) {
        setNeedsReauth(true);
        setNotice(
          t("ownership.acceptForbidden"),
        );
      } else {
        setNeedsReauth(false);
        setNotice(t("ownership.acceptFailed"));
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
      setNotice(t("ownership.cancelled"));
      await invalidate();
    } catch {
      setNotice(t("ownership.cancelFailed"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          {t("ownership.title")}
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          {t("ownership.subtitle")}
        </p>
      </div>

      {needsReauth ? (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3">
          <p className="text-sm text-glitch-text">
            {t("ownership.stepUp")}
          </p>
          <Button
            type="button"
            size="sm"
            className="mt-2"
            disabled={busy}
            onClick={() => void reauthForSensitiveAction()}
          >
            {t("ownership.confirmIdentity")}
          </Button>
        </div>
      ) : null}

      <div className="rounded-xl border border-glitch-border/70 px-4 py-3">
        <p className="text-xs text-glitch-muted">{t("ownership.currentOwner")}</p>
        <p className="font-medium text-glitch-text">
          {(header?.owner_user_id && nameOf(header.owner_user_id)) || header?.owner_user_id || "…"}
        </p>
      </div>

      {pendingQ.isLoading || headerQ.isLoading ? (
        <ListSkeleton rows={4} />
      ) : pending ? (
        <div className="space-y-3 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-4">
          <div className="flex items-center gap-2">
            <StatusBadge tone="warn">{t("ownership.pending")}</StatusBadge>
            <span className="text-sm text-glitch-text">
              → {pending.toUserId}
            </span>
          </div>
          <p className="text-xs text-glitch-muted">
            {t("ownership.expires", { date: fmt.dateTime(pending.expiresAt) })}
          </p>
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              size="sm"
              disabled={busy}
              onClick={() => void onAccept()}
            >
              {t("ownership.accept")}
            </Button>
            {isOwner ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() => void onCancel()}
              >
                {t("ownership.cancel")}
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
          {t("ownership.propose")}
        </Button>
      ) : (
        <p className="text-sm text-glitch-muted">
          {t("ownership.ownerOnly")}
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
            <DialogTitle>{t("ownership.proposeTitle")}</DialogTitle>
            <DialogDescription>
              {t("ownership.proposeBody")}
            </DialogDescription>
          </DialogHeader>
          <label className="block space-y-1.5 text-sm">
            <span className="text-xs text-glitch-muted">{t("ownership.recipient")}</span>
            <select
              value={toUserId}
              onChange={(e) => setToUserId(e.target.value)}
              className="w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2"
            >
              {recipients.map((m) => (
                <option key={m.user_id} value={m.user_id}>
                  {m.nickname || nameOf(m.user_id) || m.user_id}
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
              {t("ownership.cancel")}
            </Button>
            <Button
              type="button"
              disabled={!toUserId || busy}
              onClick={() => void onPropose()}
            >
              {t("ownership.proposeCta")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

