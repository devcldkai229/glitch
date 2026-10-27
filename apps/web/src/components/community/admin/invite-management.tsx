"use client";

import { useState } from "react";

import { StatusBadge } from "@/components/community/status-badge";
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
import {
  canCreateInvite,
  canManageInvites,
} from "@/lib/community/permissions";
import {
  actorLabelForPersona,
  actorMemberForPersona,
} from "@/lib/community/persona-actor";
import { useCommunityAdminStore } from "@/stores/community-admin-store";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function InviteManagement({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensure = useCommunityAdminStore((s) => s.ensureBundle);
  const createInvite = useCommunityAdminStore((s) => s.createInvite);
  const revoke = useCommunityAdminStore((s) => s.revokeInvite);
  const clearRevealed = useCommunityAdminStore((s) => s.clearRevealedCode);
  const bundle = useCommunityAdminStore(
    (s) => s.bundles[community.id] ?? ensure(community.id),
  );
  const peopleEnsure = useCommunityPeopleStore((s) => s.ensureBundle);
  const members = useCommunityPeopleStore(
    (s) => s.bundles[community.id]?.members ?? peopleEnsure(community.id).members,
  );

  const [createOpen, setCreateOpen] = useState(false);
  const [maxUses, setMaxUses] = useState("25");
  const [requireApproval, setRequireApproval] = useState(false);
  const [rawCode, setRawCode] = useState<string | null>(null);
  const [selectedInvite, setSelectedInvite] = useState<string | null>(null);

  const canCreate = canCreateInvite(persona) || persona === "owner";
  const canManage = canManageInvites(persona) || persona === "owner";
  const canSee = canCreate || canManage;
  const locked = bundle.meta.lifecycleState !== "ACTIVE";

  function onCreate() {
    const actor = actorMemberForPersona(
      persona,
      members,
      bundle.meta.ownerUserId,
    );
    const label = actorLabelForPersona(
      persona,
      members,
      bundle.meta.ownerUserId,
    );
    const uses = maxUses.trim() ? Number(maxUses) : null;
    const res = createInvite(community.id, {
      maxUses: Number.isFinite(uses) && uses! > 0 ? uses : null,
      expiresAt: "2099-12-31T00:00:00.000Z",
      requireApproval,
      creatorId: actor?.id ?? bundle.meta.ownerUserId,
      actorLabel: label,
    });
    if (res.ok && res.rawCode) {
      setRawCode(res.rawCode);
      setCreateOpen(false);
    }
  }

  if (!canSee) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        Requires CREATE_INVITE or MANAGE_INVITES.
      </div>
    );
  }

  const redemptions = selectedInvite
    ? bundle.redemptions.filter((r) => r.inviteId === selectedInvite)
    : [];

  return (
    <div className="mx-auto max-w-2xl space-y-6 px-4 py-6 sm:px-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl font-semibold text-glitch-text">
            Invites
          </h1>
          <p className="mt-1 text-sm text-glitch-muted">
            Raw code shown once on create. List shows prefix only.
          </p>
        </div>
        {canCreate ? (
          <Button
            type="button"
            size="sm"
            disabled={locked}
            onClick={() => setCreateOpen(true)}
          >
            Create invite
          </Button>
        ) : null}
      </div>

      <ul className="space-y-2">
        {bundle.invites.map((inv) => (
          <li
            key={inv.id}
            className="rounded-xl border border-glitch-border/70 px-4 py-3"
          >
            <div className="flex flex-wrap items-center gap-2">
              <code className="font-mono text-sm text-glitch-text">
                {inv.codePrefix}…
              </code>
              <StatusBadge
                tone={
                  inv.status === "ACTIVE"
                    ? "ok"
                    : inv.status === "REVOKED"
                      ? "danger"
                      : "warn"
                }
              >
                {inv.status}
              </StatusBadge>
              {inv.requireApproval ? (
                <StatusBadge tone="accent">approval</StatusBadge>
              ) : null}
            </div>
            <p className="mt-1 text-xs text-glitch-muted">
              Uses:{" "}
              {inv.usesRemaining == null
                ? "unlimited"
                : `${inv.usesRemaining}${inv.maxUses != null ? ` / ${inv.maxUses}` : ""}`}
              {inv.expiresAt
                ? ` · expires ${new Date(inv.expiresAt).toLocaleDateString()}`
                : ""}
            </p>
            <div className="mt-2 flex flex-wrap gap-2">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="h-7 text-xs"
                onClick={() =>
                  setSelectedInvite((id) => (id === inv.id ? null : inv.id))
                }
              >
                Redemptions
              </Button>
              {canManage && inv.status === "ACTIVE" ? (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-7 text-xs"
                  disabled={locked}
                  onClick={() =>
                    revoke(
                      community.id,
                      inv.id,
                      actorLabelForPersona(
                        persona,
                        members,
                        bundle.meta.ownerUserId,
                      ),
                    )
                  }
                >
                  Revoke
                </Button>
              ) : null}
            </div>
            {selectedInvite === inv.id ? (
              <div className="mt-3 border-t border-glitch-border/50 pt-3">
                <p className="text-xs font-medium text-glitch-muted">
                  Redemptions (read-only)
                </p>
                {redemptions.length === 0 ? (
                  <p className="mt-1 text-xs text-glitch-muted">None yet.</p>
                ) : (
                  <ul className="mt-1 space-y-1 text-sm">
                    {redemptions.map((r) => (
                      <li key={r.id}>
                        {r.redeemerDisplayName}{" "}
                        <span className="text-glitch-muted">
                          @{r.redeemerHandle} ·{" "}
                          {new Date(r.redeemedAt).toLocaleString()}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            ) : null}
          </li>
        ))}
      </ul>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Create invite</DialogTitle>
            <DialogDescription>
              Demo codes use a fictional demo- prefix — not a real secret.
            </DialogDescription>
          </DialogHeader>
          <label className="block space-y-1.5">
            <span className="text-xs text-glitch-muted">Max uses (blank = unlimited)</span>
            <Input
              value={maxUses}
              onChange={(e) => setMaxUses(e.target.value)}
              inputMode="numeric"
            />
          </label>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={requireApproval}
              onChange={(e) => setRequireApproval(e.target.checked)}
            />
            Require approval after redeem
          </label>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => setCreateOpen(false)}>
              Cancel
            </Button>
            <Button type="button" onClick={onCreate}>
              Create
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={Boolean(rawCode)}
        onOpenChange={(open) => {
          if (!open) {
            const id = Object.keys(bundle.revealedCodes)[0];
            if (id) clearRevealed(community.id, id);
            setRawCode(null);
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Copy invite code</DialogTitle>
            <DialogDescription>
              This is the only time the full code is shown.
            </DialogDescription>
          </DialogHeader>
          <code className="block break-all rounded-lg border border-glitch-border bg-glitch-surface/50 px-3 py-2 font-mono text-sm">
            {rawCode}
          </code>
          <DialogFooter>
            <Button
              type="button"
              onClick={() => {
                if (rawCode) void navigator.clipboard?.writeText(rawCode);
                setRawCode(null);
              }}
            >
              Copy & dismiss
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
