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
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Input } from "@/components/ui/input";
import type { CommunityWorld, MemberRecord } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { getCommunityClient } from "@/lib/community/community-client";
import { roleDtoToView } from "@/lib/community/mappers";
import { actorTopPriority } from "@/lib/community/permissions";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { useFormat, useT } from "@/i18n/provider";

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
  const t = useT();
  const fmt = useFormat();
  const { accessToken, can, liveBits } = useLiveCommunityGate();

  const [confirm, setConfirm] = useState<"kick" | "ban" | null>(null);
  const [banReason, setBanReason] = useState("");
  const [nick, setNick] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const rolesQ = useQuery({
    queryKey: communityQueryKeys.roles(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error("unauthorized");
      return getCommunityClient().listRoles(accessToken, community.id);
    },
    enabled: Boolean(accessToken) && open,
  });

  const live = member;
  const roles = (rolesQ.data?.items ?? []).map((r) => roleDtoToView(r, community.id));

  const actorIsOwner = Boolean(liveBits?.includes("ADMINISTRATOR"));
  const top = actorIsOwner
    ? Number.MAX_SAFE_INTEGER
    : actorTopPriority(roles, roles.filter((r) => r.isDefault).map((r) => r.id), actorIsOwner);

  const manageRoles = can("MANAGE_ROLES");
  const moderate = can("MODERATE_MEMBERS");
  const kick = can("KICK_MEMBERS");
  const ban = can("BAN_MEMBERS");
  const nickOk = can("MANAGE_NICKNAMES") || can("CHANGE_NICKNAME");

  async function runLive(fn: () => Promise<void>, okMsg: string) {
    if (!accessToken || !live) return;
    setBusy(true);
    setNotice(null);
    try {
      await fn();
      setNotice(okMsg);
    } catch {
      setNotice(t("memberSheet.failed"));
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
                  {t("memberSheet.joined", { date: fmt.dateTime(live.joinedAt) })}
                </p>
                <div className="mt-1 flex flex-wrap gap-1">
                  {live.isOwner ? <StatusBadge tone="accent">{t("memberSheet.owner")}</StatusBadge> : null}
                  <StatusBadge>{live.status}</StatusBadge>
                </div>
              </div>
            </div>

            <section>
              <h3 className="mb-2 text-xs font-medium tracking-wide text-glitch-muted uppercase">
                {t("memberSheet.roles")}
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
                            void runLive(
                              () =>
                                getCommunityClient().revokeRole(
                                  accessToken!,
                                  community.id,
                                  live.id,
                                  r.id,
                                ),
                              t("memberSheet.roleRevoked"),
                            );
                          }}
                        >
                          {t("memberSheet.remove")}
                        </Button>
                      ) : null}
                    </li>
                  ))}
              </ul>
              {manageRoles && !live.isOwner ? (
                <select
                  className="mt-2 h-8 w-full rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
                  defaultValue=""
                  aria-label={t("memberSheet.assignRoleLabel")}
                  disabled={busy}
                  onChange={(e) => {
                    const roleId = e.target.value;
                    if (!roleId) return;
                    void runLive(async () => {
                      await getCommunityClient().grantRole(
                        accessToken!,
                        community.id,
                        live.id,
                        roleId,
                      );
                    }, t("memberSheet.roleGranted")).then(() => {
                      e.target.value = "";
                    });
                  }}
                >
                  <option value="">{t("memberSheet.assignRole")}</option>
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
                  {t("memberSheet.nickname")}
                </h3>
                <div className="flex gap-2">
                  <Input
                    value={nick}
                    onChange={(e) => setNick(e.target.value)}
                    placeholder={live.nickname ?? t("memberSheet.nicknamePlaceholder")}
                  />
                  <Button
                    type="button"
                    size="sm"
                    disabled={busy}
                    onClick={() => {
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
                      }, t("memberSheet.nicknameSaved"));
                    }}
                  >
                    {t("memberSheet.save")}
                  </Button>
                </div>
              </section>
            ) : null}

            <section className="flex flex-col gap-2 border-t border-glitch-border/60 pt-4">
              <h3 className="text-xs font-medium tracking-wide text-glitch-muted uppercase">
                {t("memberSheet.moderation")}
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
                    }, t("memberSheet.timedOut"));
                  }}
                >
                  {t("memberSheet.timeout1h")}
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
                  {t("memberSheet.kick")}
                </Button>
              ) : null}
              {ban ? (
                <Button
                  type="button"
                  variant="destructive"
                  disabled={live.isOwner || busy}
                  onClick={() => setConfirm("ban")}
                >
                  {t("memberSheet.ban")}
                </Button>
              ) : null}
              {!moderate && !kick && !ban ? (
                <p className="text-xs text-glitch-muted">
                  {t("memberSheet.noActions")}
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
              {confirm === "kick" ? t("memberSheet.kickTitle") : t("memberSheet.banTitle")}
            </DialogTitle>
            <DialogDescription>
              {confirm === "kick"
                ? t("memberSheet.kickBody")
                : t("memberSheet.banBody")}
            </DialogDescription>
          </DialogHeader>
          {confirm === "ban" ? (
            <Input
              value={banReason}
              onChange={(e) => setBanReason(e.target.value)}
              placeholder={t("memberSheet.reason")}
            />
          ) : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setConfirm(null)}>
              {t("memberSheet.cancel")}
            </Button>
            <Button
              type="button"
              variant={confirm === "ban" ? "destructive" : "default"}
              disabled={busy}
              onClick={() => {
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
                }, confirm === "kick" ? t("memberSheet.kicked") : t("memberSheet.banned"));
              }}
            >
              {t("memberSheet.confirm")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
