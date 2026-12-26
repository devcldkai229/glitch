"use client";

import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";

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
import type { CommunityWorld, ManagedInvite } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { getCommunityClient } from "@/lib/community/community-client";
import { createInviteBodyFromView, inviteDtoToView, inviteRedemptionDtoToView } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { ListSkeleton } from "@/components/common/states";
import { useFormat, useT } from "@/i18n/provider";

/** Full link the invitee opens (or pastes on Discover); the page previews and redeems the code. */
function inviteLink(code: string): string {
  const origin = typeof window === "undefined" ? "" : window.location.origin;
  return `${origin}/invite/${encodeURIComponent(code)}`;
}

export function InviteManagement({ community }: { community: CommunityWorld }) {
  const { accessToken, can } = useLiveCommunityGate();
  return (
    <LiveInvites
      community={community}
      accessToken={accessToken}
      canCreate={can("CREATE_INVITE")}
      canManage={can("MANAGE_INVITES")}
    />
  );
}

function LiveInvites({
  community,
  accessToken,
  canCreate,
  canManage,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
  canCreate: boolean;
  canManage: boolean;
}) {
  const t = useT();
  const fmt = useFormat();
  const queryClient = useQueryClient();
  const canSee = canCreate || canManage;
  const [createOpen, setCreateOpen] = useState(false);
  const [maxUses, setMaxUses] = useState("25");
  const [requireApproval, setRequireApproval] = useState(false);
  const [rawCode, setRawCode] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [selectedInvite, setSelectedInvite] = useState<string | null>(null);

  const q = useQuery({
    queryKey: communityQueryKeys.invites(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().listInvites(accessToken, community.id);
    },
    enabled: Boolean(accessToken) && canSee,
  });

  const redemptionsQ = useQuery({
    queryKey: communityQueryKeys.redemptions(
      community.id,
      selectedInvite ?? "",
    ),
    queryFn: async () => {
      if (!accessToken || !selectedInvite) {
        throw new Error(t("common.sessionExpired"));
      }
      return getCommunityClient().listRedemptions(
        accessToken,
        community.id,
        selectedInvite,
      );
    },
    enabled: Boolean(accessToken) && canManage && Boolean(selectedInvite),
  });

  const invites: ManagedInvite[] = (q.data?.items ?? []).map(inviteDtoToView);
  const versions = new Map(
    (q.data?.items ?? []).map((row) => [row.id, row.version] as const),
  );
  const redemptions = (redemptionsQ.data?.items ?? []).map((row) =>
    inviteRedemptionDtoToView(row, community.id),
  );

  async function onCreate() {
    if (!accessToken) return;
    setBusy(true);
    setNotice(null);
    try {
      const uses = maxUses.trim() ? Number(maxUses) : null;
      const created = await getCommunityClient().createInvite(
        accessToken,
        community.id,
        createInviteBodyFromView({
          maxUses: Number.isFinite(uses) && uses! > 0 ? uses : null,
          expiresAt: null,
          requireApproval,
        }),
      );
      if (created.code) setRawCode(created.code);
      setCreateOpen(false);
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.invites(community.id),
      });
    } catch {
      setNotice(t("invites.createFailed"));
    } finally {
      setBusy(false);
    }
  }

  async function onRevoke(inv: ManagedInvite) {
    if (!accessToken) return;
    const version = versions.get(inv.id);
    if (version == null) {
      setNotice(t("invites.missingVersion"));
      return;
    }
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().revokeInvite(
        accessToken,
        community.id,
        inv.id,
        version,
      );
      setNotice(t("invites.revoked"));
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.invites(community.id),
      });
    } catch {
      setNotice(t("invites.revokeFailed"));
    } finally {
      setBusy(false);
    }
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {t("invites.signIn")}
      </div>
    );
  }
  if (!canSee) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {t("invites.noAccess")}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-2xl space-y-6 px-4 py-6 sm:px-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl font-semibold text-glitch-text">
            {t("invites.title")}
          </h1>
          <p className="mt-1 text-sm text-glitch-muted">
            {t("invites.subtitle")}
          </p>
        </div>
        {canCreate ? (
          <Button
            type="button"
            size="sm"
            disabled={busy}
            onClick={() => setCreateOpen(true)}
          >
            {t("invites.create")}
          </Button>
        ) : null}
      </div>

      {q.isLoading ? (
        <ListSkeleton rows={4} />
      ) : q.isError ? (
        <p className="text-sm text-glitch-muted">
          {t("invites.loadFailed")}
        </p>
      ) : (
        <ul className="space-y-2">
          {invites.map((inv) => (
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
                  {t(`invites.status.${inv.status}`)}
                </StatusBadge>
                {inv.requireApproval ? (
                  <StatusBadge tone="accent">{t("invites.approval")}</StatusBadge>
                ) : null}
              </div>
              <p className="mt-1 text-xs text-glitch-muted">
                {t("invites.uses", {
                  value:
                    inv.usesRemaining == null
                      ? t("invites.unlimited")
                      : `${inv.usesRemaining}${inv.maxUses != null ? ` / ${inv.maxUses}` : ""}`,
                })}
              </p>
              <div className="mt-2 flex flex-wrap gap-2">
                {canManage ? (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className="h-7 text-xs"
                    onClick={() =>
                      setSelectedInvite((id) =>
                        id === inv.id ? null : inv.id,
                      )
                    }
                  >
                    {t("invites.redemptions")}
                  </Button>
                ) : null}
                {canManage && inv.status === "ACTIVE" ? (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="h-7 text-xs"
                    disabled={busy}
                    onClick={() => void onRevoke(inv)}
                  >
                    {t("invites.revoke")}
                  </Button>
                ) : null}
              </div>
              {selectedInvite === inv.id ? (
                <div className="mt-3 border-t border-glitch-border/50 pt-3">
                  <p className="text-xs font-medium text-glitch-muted">
                    {t("invites.redemptionsTitle")}
                  </p>
                  {redemptionsQ.isLoading ? (
                    <p className="mt-1 text-xs text-glitch-muted">{t("invites.loading")}</p>
                  ) : redemptionsQ.isError ? (
                    <p className="mt-1 text-xs text-glitch-muted">
                      {t("invites.loadFailed")}
                    </p>
                  ) : redemptions.length === 0 ? (
                    <p className="mt-1 text-xs text-glitch-muted">{t("invites.none")}</p>
                  ) : (
                    <ul className="mt-1 space-y-1 text-sm">
                      {redemptions.map((r) => (
                        <li key={r.id}>
                          {r.redeemerDisplayName}{" "}
                          <span className="text-glitch-muted">
                            @{r.redeemerHandle} ·{" "}
                            {fmt.dateTime(r.redeemedAt)}
                          </span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              ) : null}
            </li>
          ))}
          {invites.length === 0 ? (
            <li className="text-sm text-glitch-muted">{t("invites.empty")}</li>
          ) : null}
        </ul>
      )}

      {notice ? (
        <p className="text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("invites.create")}</DialogTitle>
            <DialogDescription>
              {t("invites.createBody")}
            </DialogDescription>
          </DialogHeader>
          <label className="block space-y-1.5">
            <span className="text-xs text-glitch-muted">
              {t("invites.maxUses")}
            </span>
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
            {t("invites.requireApproval")}
          </label>
          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              onClick={() => setCreateOpen(false)}
            >
              {t("invites.cancel")}
            </Button>
            <Button type="button" disabled={busy} onClick={() => void onCreate()}>
              {t("invites.createCta")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={Boolean(rawCode)}
        onOpenChange={(open) => {
          if (!open) setRawCode(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("invites.copyTitle")}</DialogTitle>
            <DialogDescription>
              {t("invites.copyBody")}
            </DialogDescription>
          </DialogHeader>
          <code className="block break-all rounded-lg border border-glitch-border bg-glitch-surface/50 px-3 py-2 font-mono text-sm">
            {rawCode ? inviteLink(rawCode) : null}
          </code>
          <DialogFooter>
            <Button
              type="button"
              onClick={() => {
                if (rawCode) void navigator.clipboard?.writeText(inviteLink(rawCode));
                setRawCode(null);
              }}
            >
              {t("invites.copyDismiss")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

