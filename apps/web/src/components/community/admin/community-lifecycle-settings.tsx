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
import { actorLabelForPersona } from "@/lib/community/persona-actor";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useCommunityAdminStore } from "@/stores/community-admin-store";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function CommunityLifecycleSettings({
  community,
}: {
  community: CommunityWorld;
}) {
  const { live, accessToken } = useLiveCommunityGate();
  if (live) {
    return (
      <LiveLifecycle community={community} accessToken={accessToken} />
    );
  }
  return <FixtureLifecycle community={community} />;
}

function LiveLifecycle({
  community,
  accessToken,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
}) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const headerQ = useQuery({
    queryKey: [...communityQueryKeys.workspace(community.id), "header"],
    queryFn: () => {
      if (!accessToken) throw new Error("Sign in required");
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
        Sign in for lifecycle actions.
      </div>
    );
  }
  if (headerQ.isLoading) {
    return (
      <div className="flex min-h-[30vh] items-center justify-center text-sm text-glitch-muted">
        Loading…
      </div>
    );
  }
  if (headerQ.isError || !headerQ.data) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {headerQ.error instanceof Error
          ? headerQ.error.message
          : "Failed to load community."}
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
      setNotice("Community archived.");
      setArchiveOpen(false);
      await invalidate();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Archive failed.");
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
      setNotice("Community restored.");
      await invalidate();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Restore failed.");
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
      setNotice("Community deleted.");
      setDeleteOpen(false);
      await invalidate();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      if (e?.status === 403) {
        setNeedsReauth(true);
        setNotice(
          "Delete forbidden (403). Confirm identity so Cognito auth_time is fresh, then retry.",
        );
      } else {
        setNotice(e?.message ?? "Delete failed.");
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
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Leave failed.");
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          Advanced
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          Archive / restore (#9) and delete (#10) via Community Service. Owner
          only. Delete may require Cognito step-up when auth_time is stale.
        </p>
      </div>

      {needsReauth ? (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3">
          <p className="text-sm text-glitch-text">
            Confirm identity to refresh Cognito auth_time, then delete again.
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

      <div className="flex items-center gap-2">
        <span className="text-sm text-glitch-muted">Lifecycle:</span>
        {meta.lifecycleState === "ACTIVE" ? (
          <span className="text-sm text-emerald-200">ACTIVE</span>
        ) : (
          <LifecycleStateBadge state={meta.lifecycleState} />
        )}
      </div>

      {!isOwner ? (
        <p className="rounded-lg border border-glitch-border/70 px-3 py-2 text-sm text-glitch-muted">
          Archive, restore, and delete require community ownership.
        </p>
      ) : null}

      <section className="space-y-3 rounded-xl border border-glitch-border/70 p-4">
        <h2 className="text-sm font-medium text-glitch-text">Archive</h2>
        {meta.lifecycleState === "ACTIVE" ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={!isOwner || busy}
            onClick={() => setArchiveOpen(true)}
          >
            Archive community
          </Button>
        ) : meta.lifecycleState === "ARCHIVED" ? (
          <Button
            type="button"
            size="sm"
            disabled={!isOwner || busy}
            onClick={() => void runRestore()}
          >
            Restore community
          </Button>
        ) : (
          <p className="text-xs text-glitch-muted">
            Community is not active or archived.
          </p>
        )}
      </section>

      <section className="space-y-3 rounded-xl border border-red-500/40 bg-red-500/5 p-4">
        <h2 className="text-sm font-medium text-red-200">Danger Zone</h2>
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
          Delete community…
        </Button>
      </section>

      {isMember && !isOwner ? (
        <section className="space-y-3 rounded-xl border border-glitch-border/70 p-4">
          <h2 className="text-sm font-medium text-glitch-text">Leave</h2>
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
            Leave community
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
            <DialogTitle>Archive {meta.name}?</DialogTitle>
            <DialogDescription>
              The community becomes read-only. Owner can restore later.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => setArchiveOpen(false)}>
              Cancel
            </Button>
            <Button type="button" disabled={busy} onClick={() => void runArchive()}>
              Archive
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={deleteOpen} onOpenChange={setDeleteOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete {meta.name}?</DialogTitle>
            <DialogDescription>
              Type <strong className="text-glitch-text">{meta.name}</strong> to
              confirm. This calls Community #10.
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
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={confirmName !== meta.name || busy}
              onClick={() => void runDelete()}
            >
              Delete
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={leaveOpen} onOpenChange={setLeaveOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Leave {meta.name}?</DialogTitle>
            <DialogDescription>
              You will lose access until you join again (policy permitting).
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => setLeaveOpen(false)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={busy}
              onClick={() => void runLeave()}
            >
              Leave
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function FixtureLifecycle({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensure = useCommunityAdminStore((s) => s.ensureBundle);
  const archive = useCommunityAdminStore((s) => s.archiveCommunity);
  const restore = useCommunityAdminStore((s) => s.restoreCommunity);
  const deleteCommunity = useCommunityAdminStore((s) => s.deleteCommunity);
  const resetBundle = useCommunityAdminStore((s) => s.resetBundle);
  const notice = useCommunityAdminStore((s) => s.lastNotice);
  const meta = useCommunityAdminStore(
    (s) => (s.bundles[community.id] ?? ensure(community.id)).meta,
  );
  const peopleEnsure = useCommunityPeopleStore((s) => s.ensureBundle);
  const members = useCommunityPeopleStore(
    (s) => s.bundles[community.id]?.members ?? peopleEnsure(community.id).members,
  );

  const [archiveOpen, setArchiveOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [confirmName, setConfirmName] = useState("");

  const isOwner = persona === "owner";
  const label = actorLabelForPersona(persona, members, meta.ownerUserId);

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          Advanced
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          Archive / restore and Danger Zone — owner-only. No message purge;
          delete is a local DELETING preview.
        </p>
      </div>

      <div className="flex items-center gap-2">
        <span className="text-sm text-glitch-muted">Lifecycle:</span>
        {meta.lifecycleState === "ACTIVE" ? (
          <span className="text-sm text-emerald-200">ACTIVE</span>
        ) : (
          <LifecycleStateBadge state={meta.lifecycleState} />
        )}
      </div>

      {!isOwner ? (
        <p className="rounded-lg border border-glitch-border/70 px-3 py-2 text-sm text-glitch-muted">
          Archive, restore, and delete require the Owner persona (API #9 / #10).
        </p>
      ) : null}

      <section className="space-y-3 rounded-xl border border-glitch-border/70 p-4">
        <h2 className="text-sm font-medium text-glitch-text">Archive</h2>
        <p className="text-xs text-glitch-muted">
          Archived communities are read-only in this preview. Messaging purge is
          not simulated.
        </p>
        {meta.lifecycleState === "ACTIVE" ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={!isOwner}
            onClick={() => setArchiveOpen(true)}
          >
            Archive community
          </Button>
        ) : meta.lifecycleState === "ARCHIVED" ? (
          <Button
            type="button"
            size="sm"
            disabled={!isOwner}
            onClick={() => restore(community.id, isOwner, label)}
          >
            Restore community
          </Button>
        ) : (
          <p className="text-xs text-glitch-muted">
            Community is DELETING — restore fixtures to continue testing.
          </p>
        )}
      </section>

      <section className="space-y-3 rounded-xl border border-red-500/40 bg-red-500/5 p-4">
        <h2 className="text-sm font-medium text-red-200">Danger Zone</h2>
        <p className="text-xs text-glitch-muted">
          Marks local DELETING state. No real erase. Type the exact community
          name to confirm.
        </p>
        <Button
          type="button"
          variant="destructive"
          size="sm"
          disabled={!isOwner || meta.lifecycleState === "DELETING"}
          onClick={() => {
            setConfirmName("");
            setDeleteOpen(true);
          }}
        >
          Delete community…
        </Button>
      </section>

      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="text-xs"
        onClick={() => resetBundle(community.id)}
      >
        Reset admin fixtures
      </Button>

      {notice ? (
        <p className="text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}

      <Dialog open={archiveOpen} onOpenChange={setArchiveOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Archive {meta.name}?</DialogTitle>
            <DialogDescription>
              The community becomes read-only in this preview. Owner can restore
              later.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              onClick={() => setArchiveOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              onClick={() => {
                archive(community.id, isOwner, label);
                setArchiveOpen(false);
              }}
            >
              Archive
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={deleteOpen} onOpenChange={setDeleteOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete {meta.name}?</DialogTitle>
            <DialogDescription>
              Type <strong className="text-glitch-text">{meta.name}</strong> to
              confirm. Local DELETING only — use Reset fixtures after.
            </DialogDescription>
          </DialogHeader>
          <Input
            value={confirmName}
            onChange={(e) => setConfirmName(e.target.value)}
            placeholder={meta.name}
            className="border-glitch-border"
          />
          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              onClick={() => setDeleteOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={confirmName !== meta.name}
              onClick={() => {
                const res = deleteCommunity(
                  community.id,
                  isOwner,
                  confirmName,
                  label,
                );
                if (res.ok) setDeleteOpen(false);
              }}
            >
              Mark DELETING
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
