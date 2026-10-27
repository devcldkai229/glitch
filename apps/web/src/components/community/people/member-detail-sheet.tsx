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
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Input } from "@/components/ui/input";
import type { CommunityWorld, MemberRecord } from "@/data/community/types";
import {
  actorTopPriority,
  canBanMembers,
  canKickMembers,
  canManageRoles,
  canModerateMembers,
  hasCapability,
} from "@/lib/community/permissions";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function MemberDetailSheet({
  community,
  member,
  open,
  onOpenChange,
}: {
  community: CommunityWorld;
  member: MemberRecord | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensureBundle = useCommunityPeopleStore((s) => s.ensureBundle);
  const assignRole = useCommunityPeopleStore((s) => s.assignRole);
  const revokeRole = useCommunityPeopleStore((s) => s.revokeRole);
  const setNickname = useCommunityPeopleStore((s) => s.setNickname);
  const timeoutMember = useCommunityPeopleStore((s) => s.timeoutMember);
  const kickMember = useCommunityPeopleStore((s) => s.kickMember);
  const banMember = useCommunityPeopleStore((s) => s.banMember);

  const [confirm, setConfirm] = useState<"kick" | "ban" | null>(null);
  const [banReason, setBanReason] = useState("");
  const [nick, setNick] = useState("");

  const bundle = ensureBundle(community.id);
  const live = member
    ? bundle.members.find((m) => m.id === member.id) ?? member
    : null;

  const actorIsOwner = persona === "owner";
  const top = actorIsOwner
    ? Number.MAX_SAFE_INTEGER
    : actorTopPriority(
        bundle.roles,
        persona === "moderator"
          ? bundle.roles.filter((r) => r.name === "Moderator").map((r) => r.id)
          : bundle.roles.filter((r) => r.isDefault).map((r) => r.id),
        actorIsOwner,
      );

  if (!live) {
    return (
      <Sheet open={open} onOpenChange={onOpenChange}>
        <SheetContent side="right" className="w-full sm:max-w-md" />
      </Sheet>
    );
  }

  return (
    <>
      <Sheet open={open} onOpenChange={onOpenChange}>
        <SheetContent side="right" className="w-full overflow-y-auto sm:max-w-md">
          <SheetHeader>
            <SheetTitle className="font-display">{live.displayName}</SheetTitle>
            <SheetDescription>@{live.handle} · community member card</SheetDescription>
          </SheetHeader>
          <div className="flex flex-col gap-4 px-4 pb-6">
            <div className="flex items-center gap-3">
              <span className="flex size-14 items-center justify-center rounded-full bg-glitch-surface font-display text-lg font-semibold">
                {live.lettermark}
              </span>
              <div>
                <p className="text-sm text-glitch-text">
                  {live.nickname ? (
                    <>
                      <span className="font-medium">{live.nickname}</span>
                      <span className="text-glitch-muted"> · {live.displayName}</span>
                    </>
                  ) : (
                    live.displayName
                  )}
                </p>
                <p className="text-xs text-glitch-muted">
                  Joined {new Date(live.joinedAt).toLocaleString()}
                </p>
                <div className="mt-1 flex flex-wrap gap-1">
                  {live.isOwner ? <StatusBadge tone="accent">Owner</StatusBadge> : null}
                  <StatusBadge>{live.status}</StatusBadge>
                </div>
              </div>
            </div>

            <section>
              <h3 className="mb-2 text-xs font-medium tracking-wide text-glitch-muted uppercase">
                Roles
              </h3>
              <ul className="flex flex-wrap gap-1.5">
                {bundle.roles
                  .filter((r) => live.roleIds.includes(r.id))
                  .map((r) => (
                    <li key={r.id} className="flex items-center gap-1">
                      <span
                        className="rounded-full px-2 py-0.5 text-[11px] text-glitch-bg"
                        style={{ backgroundColor: r.color }}
                      >
                        {r.name}
                      </span>
                      {canManageRoles(persona) && !r.isDefault && !live.isOwner ? (
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          className="h-6 px-1.5 text-[10px]"
                          onClick={() => revokeRole(community.id, live.id, r.id)}
                        >
                          Remove
                        </Button>
                      ) : null}
                    </li>
                  ))}
              </ul>
              {canManageRoles(persona) && !live.isOwner ? (
                <select
                  className="mt-2 h-8 w-full rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
                  defaultValue=""
                  aria-label="Assign role"
                  onChange={(e) => {
                    if (e.target.value) {
                      assignRole(community.id, live.id, e.target.value);
                      e.target.value = "";
                    }
                  }}
                >
                  <option value="">Assign role…</option>
                  {bundle.roles
                    .filter(
                      (r) =>
                        !r.isDefault &&
                        !live.roleIds.includes(r.id) &&
                        r.priority < top,
                    )
                    .map((r) => (
                      <option key={r.id} value={r.id}>
                        {r.name}
                      </option>
                    ))}
                </select>
              ) : null}
            </section>

            {hasCapability(persona, "MANAGE_NICKNAMES") ||
            hasCapability(persona, "CHANGE_NICKNAME") ? (
              <section>
                <h3 className="mb-2 text-xs font-medium tracking-wide text-glitch-muted uppercase">
                  Nickname
                </h3>
                <div className="flex gap-2">
                  <Input
                    value={nick}
                    onChange={(e) => setNick(e.target.value)}
                    placeholder={live.nickname ?? "Community nickname"}
                  />
                  <Button
                    type="button"
                    size="sm"
                    onClick={() => {
                      setNickname(community.id, live.id, nick);
                      setNick("");
                    }}
                  >
                    Save
                  </Button>
                </div>
              </section>
            ) : null}

            <section className="flex flex-col gap-2 border-t border-glitch-border/60 pt-4">
              <h3 className="text-xs font-medium tracking-wide text-glitch-muted uppercase">
                Moderation
              </h3>
              {canModerateMembers(persona) ? (
                <Button
                  type="button"
                  variant="outline"
                  className="border-glitch-border"
                  disabled={live.isOwner}
                  onClick={() => {
                    const until = new Date(
                      Date.now() + 60 * 60 * 1000,
                    ).toISOString();
                    timeoutMember(community.id, live.id, until, actorIsOwner);
                  }}
                >
                  Timeout 1 hour
                </Button>
              ) : null}
              {canKickMembers(persona) ? (
                <Button
                  type="button"
                  variant="outline"
                  className="border-glitch-border"
                  disabled={live.isOwner}
                  onClick={() => setConfirm("kick")}
                >
                  Kick
                </Button>
              ) : null}
              {canBanMembers(persona) ? (
                <Button
                  type="button"
                  variant="destructive"
                  disabled={live.isOwner}
                  onClick={() => setConfirm("ban")}
                >
                  Ban
                </Button>
              ) : null}
              {!canModerateMembers(persona) &&
              !canKickMembers(persona) &&
              !canBanMembers(persona) ? (
                <p className="text-xs text-glitch-muted">
                  No moderation actions for this preview persona.
                </p>
              ) : null}
            </section>
          </div>
        </SheetContent>
      </Sheet>

      <Dialog open={confirm !== null} onOpenChange={() => setConfirm(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {confirm === "kick" ? "Kick member?" : "Ban member?"}
            </DialogTitle>
            <DialogDescription>
              {confirm === "kick"
                ? "Removes them from the community in this preview. They may rejoin if policy allows."
                : "Creates an active ban. Unban will leave them as LEFT — they must rejoin."}
            </DialogDescription>
          </DialogHeader>
          {confirm === "ban" ? (
            <Input
              value={banReason}
              onChange={(e) => setBanReason(e.target.value)}
              placeholder="Reason"
            />
          ) : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setConfirm(null)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant={confirm === "ban" ? "destructive" : "default"}
              onClick={() => {
                if (confirm === "kick") {
                  kickMember(community.id, live.id, actorIsOwner);
                } else {
                  banMember(
                    community.id,
                    live.id,
                    actorIsOwner,
                    banReason,
                    null,
                  );
                }
                setConfirm(null);
                onOpenChange(false);
              }}
            >
              Confirm
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
