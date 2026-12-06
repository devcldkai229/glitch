"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { LifecycleStateBadge } from "@/components/community/admin/lifecycle-badges";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { workspaceHydrateQueryKey } from "@/hooks/use-workspace-hydrate";
import { IdentityApiError } from "@/lib/api/errors";
import { reauthForSensitiveAction } from "@/lib/auth/reauth-sensitive";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityHeaderToAdminMeta } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useT } from "@/i18n/provider";

export function CommunityLifecycleSettings({
  community,
}: {
  community: CommunityWorld;
}) {
  const { accessToken } = useLiveCommunityGate();
  return (
    <LiveLifecycle community={community} accessToken={accessToken} />
  );
}

function LiveLifecycle({
  community,
  accessToken,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
}) {
  const t = useT();
  const router = useRouter();
  const queryClient = useQueryClient();
  const headerQ = useQuery({
    queryKey: [...communityQueryKeys.workspace(community.id), "header"],
    queryFn: () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().getHeader(accessToken, community.id);
    },
    enabled: Boolean(accessToken),
  });

  const [archiveOpen, setArchiveOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [leaveOpen, setLeaveOpen] = useState(false);
  const [confirmName, setConfirmName] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [needsReauth, setNeedsReauth] = useState(false);

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {t("lifecycle.signIn")}
      </div>
    );
  }
  if (headerQ.isLoading) {
    return (
      <div className="flex min-h-[30vh] items-center justify-center text-sm text-glitch-muted">
        {t("lifecycle.loading")}
      </div>
    );
  }
  if (headerQ.isError || !headerQ.data) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {headerQ.error instanceof Error
          ? headerQ.error.message
          : t("lifecycle.loadFailed")}
      </div>
    );
  }

  const header = headerQ.data;
  const meta = communityHeaderToAdminMeta(header);
  const isOwner = Boolean(header.is_owner);
  const isMember = Boolean(header.is_member);
  const version = header.version;

  async function invalidate() {
    void queryClient.invalidateQueries({
      queryKey: workspaceHydrateQueryKey(community.slug),
    });
    void queryClient.invalidateQueries({
      queryKey: communityQueryKeys.workspace(community.id),
    });
    await headerQ.refetch();
  }

  async function runArchive() {
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().archiveCommunity(accessToken!, community.id, {
        version,
      });
      setNotice(t("lifecycle.archived"));
      setArchiveOpen(false);
      await invalidate();
    } catch {
      setNotice(t("lifecycle.archiveFailed"));
    } finally {
      setBusy(false);
    }
  }

  async function runRestore() {
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().restoreCommunity(accessToken!, community.id, {
        version,
      });
      setNotice(t("lifecycle.restored"));
      await invalidate();
    } catch {
      setNotice(t("lifecycle.restoreFailed"));
    } finally {
      setBusy(false);
    }
  }

  async function runDelete() {
    setBusy(true);
    setNotice(null);
    setNeedsReauth(false);
    try {
      await getCommunityClient().deleteCommunity(accessToken!, community.id, {
        version,
      });
      setNotice(t("lifecycle.deleted"));
      setDeleteOpen(false);
      await invalidate();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      if (e?.status === 403) {
        setNeedsReauth(true);
        setNotice(
          t("lifecycle.deleteForbidden"),
        );
      } else {
        setNotice(t("lifecycle.deleteFailed"));
      }
    } finally {
      setBusy(false);
    }
  }

  async function runLeave() {
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().leaveCommunity(accessToken!, community.id);
      setLeaveOpen(false);
      void queryClient.invalidateQueries({ queryKey: communityQueryKeys.all });
      router.push("/app/discover/communities");
    } catch {
      setNotice(t("lifecycle.leaveFailed"));
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          {t("lifecycle.title")}
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          Archive / restore (#9) and delete (#10) via Community Service. Owner
          only. Delete may require Cognito step-up when auth_time is stale.
        </p>
      </div>

      {needsReauth ? (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3">
          <p className="text-sm text-glitch-text">
            {t("lifecycle.stepUp")}
          </p>
          <Button
            type="button"
            size="sm"
            className="mt-2"
            disabled={busy}
            onClick={() => void reauthForSensitiveAction()}
          >
            {t("lifecycle.confirmIdentity")}
          </Button>
        </div>
      ) : null}

      <div className="flex items-center gap-2">
        <span className="text-sm text-glitch-muted">{t("lifecycle.state")}</span>
        {meta.lifecycleState === "ACTIVE" ? (
          <span className="text-sm text-emerald-700 dark:text-emerald-200">{t("lifecycle.active")}</span>
        ) : (
          <LifecycleStateBadge state={meta.lifecycleState} />
        )}
      </div>

      {!isOwner ? (
        <p className="rounded-lg border border-glitch-border/70 px-3 py-2 text-sm text-glitch-muted">
          {t("lifecycle.ownerOnly")}
        </p>
      ) : null}

      <section className="space-y-3 rounded-xl border border-glitch-border/70 p-4">
        <h2 className="text-sm font-medium text-glitch-text">{t("lifecycle.archive")}</h2>
        {meta.lifecycleState === "ACTIVE" ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={!isOwner || busy}
            onClick={() => setArchiveOpen(true)}
          >
            {t("lifecycle.archiveCommunity")}
          </Button>
        ) : meta.lifecycleState === "ARCHIVED" ? (
          <Button
            type="button"
            size="sm"
            disabled={!isOwner || busy}
            onClick={() => void runRestore()}
          >
            {t("lifecycle.restoreCommunity")}
          </Button>
        ) : (
          <p className="text-xs text-glitch-muted">
            {t("lifecycle.notActive")}
          </p>
        )}
      </section>

      <section className="space-y-3 rounded-xl border border-red-500/40 bg-red-500/5 p-4">
        <h2 className="text-sm font-medium text-red-200">{t("lifecycle.dangerZone")}</h2>
        <Button
          type="button"
          variant="destructive"
          size="sm"
          disabled={!isOwner || meta.lifecycleState === "DELETING" || busy}
          onClick={() => {
            setConfirmName("");
            setDeleteOpen(true);
          }}
        >
          {t("lifecycle.deleteCommunity")}
        </Button>
      </section>

      {isMember && !isOwner ? (
        <section className="space-y-3 rounded-xl border border-glitch-border/70 p-4">
          <h2 className="text-sm font-medium text-glitch-text">{t("lifecycle.leave")}</h2>
          <p className="text-xs text-glitch-muted">
            Leave this community (#12). Owners must transfer ownership first.
          </p>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={() => setLeaveOpen(true)}
          >
            {t("lifecycle.leaveCommunity")}
          </Button>
        </section>
      ) : null}

      {notice ? (
        <p className="text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}

      <Dialog open={archiveOpen} onOpenChange={setArchiveOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("lifecycle.archiveTitle", { name: meta.name })}</DialogTitle>
            <DialogDescription>
              {t("lifecycle.archiveBody")}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => setArchiveOpen(false)}>
              {t("lifecycle.cancel")}
            </Button>
            <Button type="button" disabled={busy} onClick={() => void runArchive()}>
              {t("lifecycle.archive")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={deleteOpen} onOpenChange={setDeleteOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("lifecycle.deleteTitle", { name: meta.name })}</DialogTitle>
            <DialogDescription>
              {t("lifecycle.deleteBody")}
            </DialogDescription>
          </DialogHeader>
          <Input
            value={confirmName}
            onChange={(e) => setConfirmName(e.target.value)}
            placeholder={meta.name}
            className="border-glitch-border"
          />
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => setDeleteOpen(false)}>
              {t("lifecycle.cancel")}
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={confirmName !== meta.name || busy}
              onClick={() => void runDelete()}
            >
              {t("lifecycle.delete")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={leaveOpen} onOpenChange={setLeaveOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("lifecycle.leaveTitle", { name: meta.name })}</DialogTitle>
            <DialogDescription>
              {t("lifecycle.leaveBody")}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => setLeaveOpen(false)}>
              {t("lifecycle.cancel")}
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={busy}
              onClick={() => void runLeave()}
            >
              {t("lifecycle.leave")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

