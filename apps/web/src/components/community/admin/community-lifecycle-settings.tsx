"use client";

import { useState } from "react";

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
import { actorLabelForPersona } from "@/lib/community/persona-actor";
import { useCommunityAdminStore } from "@/stores/community-admin-store";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function CommunityLifecycleSettings({
  community,
}: {
  community: CommunityWorld;
}) {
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
