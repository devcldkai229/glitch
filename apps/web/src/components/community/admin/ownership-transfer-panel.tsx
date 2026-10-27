"use client";

import { useState } from "react";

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
import { findPendingTransfer } from "@/lib/community/ownership";
import {
  actorLabelForPersona,
  actorMemberForPersona,
} from "@/lib/community/persona-actor";
import { useCommunityAdminStore } from "@/stores/community-admin-store";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function OwnershipTransferPanel({
  community,
}: {
  community: CommunityWorld;
}) {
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
