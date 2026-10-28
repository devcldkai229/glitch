"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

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
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import { roleDtoToView } from "@/lib/community/mappers";
import {
  actorTopPriority,
  canBanMembers,
  canKickMembers,
  canManageRoles,
  canModerateMembers,
  hasCapability,
  hasEffectiveCapability,
} from "@/lib/community/permissions";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useCommunityPeopleStore } from "@/stores/community-people-store";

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
  const { live: isLive, accessToken, can, liveBits, persona } =
    useLiveCommunityGate();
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
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const rolesQ = useQuery({
    queryKey: communityQueryKeys.roles(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().listRoles(accessToken, community.id);
    },
    enabled: isLive && Boolean(accessToken) && open,
  });

  const bundle = ensureBundle(community.id);
  const live = member
    ? bundle.members.find((m) => m.id === member.id) ?? member
    : null;

  const roles = isLive
    ? (rolesQ.data?.items ?? []).map((r) => roleDtoToView(r, community.id))
    : bundle.roles;

  const actorIsOwner = isLive
    ? Boolean(liveBits?.includes("ADMINISTRATOR"))
    : persona === "owner";
  const top = actorIsOwner
    ? Number.MAX_SAFE_INTEGER
    : actorTopPriority(
        roles,
        persona === "moderator"
          ? roles.filter((r) => r.name === "Moderator").map((r) => r.id)
          : roles.filter((r) => r.isDefault).map((r) => r.id),
        actorIsOwner,
      );

  const manageRoles = isLive
    ? can("MANAGE_ROLES")
    : canManageRoles(persona);
  const moderate = isLive
    ? can("MODERATE_MEMBERS")
    : canModerateMembers(persona);
  const kick = isLive ? can("KICK_MEMBERS") : canKickMembers(persona);
  const ban = isLive ? can("BAN_MEMBERS") : canBanMembers(persona);
  const nickOk = isLive
    ? hasEffectiveCapability(persona, liveBits, "MANAGE_NICKNAMES") ||
      hasEffectiveCapability(persona, liveBits, "CHANGE_NICKNAME")
    : hasCapability(persona, "MANAGE_NICKNAMES") ||
      hasCapability(persona, "CHANGE_NICKNAME");

  async function runLive(fn: () => Promise<void>, okMsg: string) {
    if (!accessToken || !live) return;
    setBusy(true);
    setNotice(null);
    try {
      await fn();
      setNotice(okMsg);
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Action failed.");
    } finally {
      setBusy(false);
    }
  }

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
                {roles
                  .filter((r) => live.roleIds.includes(r.id))
                  .map((r) => (
                    <li key={r.id} className="flex items-center gap-1">
                      <span
                        className="rounded-full px-2 py-0.5 text-[11px] text-glitch-bg"
                        style={{ backgroundColor: r.color }}
                      >
                        {r.name}
                      </span>
                      {manageRoles && !r.isDefault && !live.isOwner ? (
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          className="h-6 px-1.5 text-[10px]"
                          disabled={busy}
                          onClick={() => {
                            if (!isLive) {
                              revokeRole(community.id, live.id, r.id);
                              return;
                            }
                            void runLive(
                              () =>
                                getCommunityClient().revokeRole(
                                  accessToken!,
                                  community.id,
                                  live.id,
                                  r.id,
                                ),
                              "Role revoked.",
                            );
                          }}
                        >
                          Remove
                        </Button>
                      ) : null}
                    </li>
                  ))}
              </ul>
              {manageRoles && !live.isOwner ? (
                <select
                  className="mt-2 h-8 w-full rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
                  defaultValue=""
                  aria-label="Assign role"
                  disabled={busy}
                  onChange={(e) => {
                    const roleId = e.target.value;
                    if (!roleId) return;
                    if (!isLive) {
                      assignRole(community.id, live.id, roleId);
                      e.target.value = "";
                      return;
                    }
                    void runLive(async () => {
                      await getCommunityClient().grantRole(
                        accessToken!,
                        community.id,
                        live.id,
                        roleId,
                      );
                    }, "Role granted.").then(() => {
                      e.target.value = "";
                    });
                  }}
                >
                  <option value="">Assign role…</option>
                  {roles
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

            {nickOk ? (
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
                    disabled={busy}
                    onClick={() => {
                      if (!isLive) {
                        setNickname(community.id, live.id, nick);
                        setNick("");
                        return;
                      }
                      void runLive(async () => {
                        const card = await getCommunityClient().getMember(
                          accessToken!,
                          community.id,
                          live.id,
                        );
                        await getCommunityClient().patchMember(
                          accessToken!,
                          community.id,
                          live.id,
                          { version: card.version, nickname: nick || null },
                        );
                        setNick("");
                      }, "Nickname saved.");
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
              {moderate ? (
                <Button
                  type="button"
                  variant="outline"
                  className="border-glitch-border"
                  disabled={live.isOwner || busy}
                  onClick={() => {
                    const until = new Date(
                      Date.now() + 60 * 60 * 1000,
                    ).toISOString();
                    if (!isLive) {
                      timeoutMember(community.id, live.id, until, actorIsOwner);
                      return;
                    }
                    void runLive(async () => {
                      const card = await getCommunityClient().getMember(
                        accessToken!,
                        community.id,
                        live.id,
                      );
                      await getCommunityClient().patchMember(
                        accessToken!,
                        community.id,
                        live.id,
                        { version: card.version, muted_until: until },
                      );
                    }, "Timed out 1 hour.");
                  }}
                >
                  Timeout 1 hour
                </Button>
              ) : null}
              {kick ? (
                <Button
                  type="button"
                  variant="outline"
                  className="border-glitch-border"
                  disabled={live.isOwner || busy}
                  onClick={() => setConfirm("kick")}
                >
                  Kick
                </Button>
              ) : null}
              {ban ? (
                <Button
                  type="button"
                  variant="destructive"
                  disabled={live.isOwner || busy}
                  onClick={() => setConfirm("ban")}
                >
                  Ban
                </Button>
              ) : null}
              {!moderate && !kick && !ban ? (
                <p className="text-xs text-glitch-muted">
                  No moderation actions for this preview persona.
                </p>
              ) : null}
              {notice ? (
                <p className="text-xs text-glitch-muted" role="status">
                  {notice}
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
              disabled={busy}
              onClick={() => {
                if (!isLive) {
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
                  return;
                }
                void runLive(async () => {
                  if (confirm === "kick") {
                    await getCommunityClient().kickMember(
                      accessToken!,
                      community.id,
                      live.id,
                    );
                  } else {
                    await getCommunityClient().banMember(
                      accessToken!,
                      community.id,
                      live.id,
                      { reason: banReason.trim() || null },
                    );
                  }
                  setConfirm(null);
                  onOpenChange(false);
                }, confirm === "kick" ? "Member kicked." : "Member banned.");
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
