"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useQuery, useQueryClient } from "@tanstack/react-query";

import { StatusBadge } from "@/components/community/status-badge";
import { buttonVariants } from "@/components/ui/button";
import type {
  ChannelOverride,
  CommunityWorld,
  OverrideState,
  PermissionBit,
} from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { IdentityApiError } from "@/lib/api/errors";
import { findChannel } from "@/lib/community/channel-tree";
import { getCommunityClient } from "@/lib/community/community-client";
import {
  applyOverrideBit,
  effectiveChannelPermissions,
  overrideStateFor,
} from "@/lib/community/effective-permissions";
import {
  overrideBitsToPutBody,
  overrideDtoToView,
  roleDtoToView,
} from "@/lib/community/mappers";
import {
  PERMISSION_CATALOG,
  PERMISSION_GROUPS,
} from "@/lib/community/permission-catalog";
import {
  canManageRoles,
  canViewChannel,
} from "@/lib/community/permissions";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { cn } from "@/lib/utils";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { ListSkeleton } from "@/components/common/states";

const STATES: OverrideState[] = ["INHERIT", "ALLOW", "DENY"];

export function ChannelOverridesPanel({
  community,
  channelId,
}: {
  community: CommunityWorld;
  channelId: string;
}) {
  const { live, accessToken, can } = useLiveCommunityGate();
  if (live) {
    return (
      <LiveOverridesPanel
        community={community}
        channelId={channelId}
        accessToken={accessToken}
        allowed={can("MANAGE_ROLES")}
      />
    );
  }
  return (
    <FixtureOverridesPanel community={community} channelId={channelId} />
  );
}

function LiveOverridesPanel({
  community,
  channelId,
  accessToken,
  allowed,
}: {
  community: CommunityWorld;
  channelId: string;
  accessToken: string | undefined;
  allowed: boolean;
}) {
  const queryClient = useQueryClient();
  const ensureWorkspace = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const workspace = ensureWorkspace(community.id);
  const channel = findChannel(workspace, channelId, () => true);

  const [principalType, setPrincipalType] = useState<"ROLE" | "MEMBER">("ROLE");
  const [principalId, setPrincipalId] = useState("");
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const rolesQ = useQuery({
    queryKey: communityQueryKeys.roles(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().listRoles(accessToken, community.id);
    },
    enabled: Boolean(accessToken) && allowed,
  });

  const membersQ = useQuery({
    queryKey: communityQueryKeys.members(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().listMembers(accessToken, community.id, {
        limit: 100,
      });
    },
    enabled: Boolean(accessToken) && allowed && principalType === "MEMBER",
  });

  const overridesQ = useQuery({
    queryKey: communityQueryKeys.overrides(channelId),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().listOverrides(accessToken, channelId);
    },
    enabled: Boolean(accessToken) && allowed,
  });

  const roles = useMemo(
    () =>
      (rolesQ.data?.items ?? []).map((r) => roleDtoToView(r, community.id)),
    [rolesQ.data?.items, community.id],
  );

  const members = useMemo(
    () =>
      (membersQ.data?.items ?? []).map((m) => ({
        id: m.user_id,
        displayName: m.user_id.slice(0, 8),
      })),
    [membersQ.data?.items],
  );

  const effectivePrincipalId =
    principalId ||
    (principalType === "ROLE" ? roles[0]?.id ?? "" : members[0]?.id ?? "");

  const overrides: ChannelOverride[] = useMemo(
    () =>
      (overridesQ.data?.items ?? []).map((row) =>
        overrideDtoToView(row, community.id),
      ),
    [overridesQ.data?.items, community.id],
  );

  const override = overrides.find(
    (o) =>
      o.channelId === channelId &&
      o.principalType === principalType &&
      o.principalId === effectivePrincipalId,
  );

  async function setBit(bit: PermissionBit, state: OverrideState) {
    if (!accessToken || !effectivePrincipalId || !channel) return;
    const nextBits = applyOverrideBit(override?.bits ?? {}, bit, state);
    const body = overrideBitsToPutBody(nextBits);
    const allInherit =
      Object.keys(nextBits).length === 0 ||
      Object.values(nextBits).every((s) => s === "INHERIT");

    setBusy(true);
    setNotice(null);
    try {
      if (allInherit) {
        await getCommunityClient().deleteOverride(
          accessToken,
          channel.id,
          principalType,
          effectivePrincipalId,
        );
      } else {
        await getCommunityClient().putOverride(
          accessToken,
          channel.id,
          principalType,
          effectivePrincipalId,
          body,
        );
      }
      void queryClient.invalidateQueries({
        queryKey: communityQueryKeys.overrides(channelId),
      });
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      // 404 on delete when no row yet is fine
      if (!(e?.status === 404 && allInherit)) {
        setNotice(e?.message ?? "Override update failed.");
      } else {
        void queryClient.invalidateQueries({
          queryKey: communityQueryKeys.overrides(channelId),
        });
      }
    } finally {
      setBusy(false);
    }
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-md px-4 py-16 text-center text-sm text-glitch-muted">
        Sign in to manage channel overrides.
      </div>
    );
  }

  if (!channel) {
    return (
      <div className="mx-auto max-w-md px-4 py-16 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Channel unavailable
        </h1>
        <Link
          href={`/app/communities/${community.slug}/overview`}
          className={cn(
            buttonVariants({ variant: "link" }),
            "mt-4 text-glitch-accent",
          )}
        >
          Back
        </Link>
      </div>
    );
  }

  if (!allowed) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          Channel overrides
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">Requires MANAGE_ROLES.</p>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <p className="text-xs text-glitch-muted">
        <Link
          href={`/app/communities/${community.slug}/channels/${channel.id}`}
          className="text-glitch-accent hover:underline"
        >
          #{channel.name}
        </Link>{" "}
        · permissions · live #43–45
      </p>
      <h1 className="mt-1 font-display text-2xl font-semibold text-glitch-text">
        Channel overrides
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        Three-state INHERIT / ALLOW / DENY. Clearing all bits deletes the
        override row.
      </p>

      {notice ? (
        <p className="mt-3 text-xs text-glitch-muted" role="status">
          {notice}
        </p>
      ) : null}

      {overridesQ.isLoading || rolesQ.isLoading ? (
        <ListSkeleton rows={4} />
      ) : overridesQ.isError ? (
        <p className="mt-6 text-sm text-glitch-muted">
          {overridesQ.error instanceof Error
            ? overridesQ.error.message
            : "Failed to load overrides."}
        </p>
      ) : (
        <>
          <div className="mt-6 flex flex-wrap gap-3">
            <select
              className="h-9 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
              value={principalType}
              onChange={(e) => {
                const t = e.target.value as "ROLE" | "MEMBER";
                setPrincipalType(t);
                setPrincipalId("");
              }}
            >
              <option value="ROLE">Role</option>
              <option value="MEMBER">Member</option>
            </select>
            <select
              className="h-9 min-w-[10rem] rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
              value={effectivePrincipalId}
              onChange={(e) => setPrincipalId(e.target.value)}
            >
              {principalType === "ROLE"
                ? roles.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))
                : members.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.displayName}
                    </option>
                  ))}
            </select>
            <StatusBadge>{channel.visibility}</StatusBadge>
          </div>

          <div className="mt-6 space-y-6">
            {PERMISSION_GROUPS.map((g) => {
              const bits = PERMISSION_CATALOG.filter((p) => p.group === g.id);
              return (
                <section key={g.id}>
                  <h2 className="mb-2 text-xs font-medium tracking-wide text-glitch-muted uppercase">
                    {g.label}
                  </h2>
                  <ul className="space-y-2">
                    {bits.map((p) => {
                      const state = overrideStateFor(
                        override,
                        p.bit as PermissionBit,
                      );
                      return (
                        <li
                          key={p.bit}
                          className="flex flex-wrap items-center gap-2 rounded-lg border border-glitch-border/50 px-3 py-2"
                        >
                          <span className="min-w-0 flex-1 text-sm text-glitch-text">
                            {p.label}
                          </span>
                          <div className="flex gap-1">
                            {STATES.map((st) => (
                              <button
                                key={st}
                                type="button"
                                disabled={busy || !effectivePrincipalId}
                                className={cn(
                                  "rounded-md px-2 py-1 text-[10px] font-medium",
                                  state === st
                                    ? st === "DENY"
                                      ? "bg-red-500/20 text-red-300"
                                      : st === "ALLOW"
                                        ? "bg-emerald-500/20 text-emerald-300"
                                        : "bg-glitch-surface text-glitch-text"
                                    : "text-glitch-muted hover:bg-glitch-surface/50",
                                )}
                                onClick={() =>
                                  void setBit(p.bit as PermissionBit, st)
                                }
                              >
                                {st}
                              </button>
                            ))}
                          </div>
                        </li>
                      );
                    })}
                  </ul>
                </section>
              );
            })}
          </div>
        </>
      )}
    </div>
  );
}

function FixtureOverridesPanel({
  community,
  channelId,
}: {
  community: CommunityWorld;
  channelId: string;
}) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensurePeople = useCommunityPeopleStore((s) => s.ensureBundle);
  const ensureWorkspace = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const setOverrideBit = useCommunityPeopleStore((s) => s.setOverrideBit);

  const people = ensurePeople(community.id);
  const workspace = ensureWorkspace(community.id);
  const channel = findChannel(workspace, channelId, (ch) =>
    canViewChannel(persona === "visitor" ? "member" : persona, ch),
  );

  const roles = people.roles;
  const [principalType, setPrincipalType] = useState<"ROLE" | "MEMBER">("ROLE");
  const [principalId, setPrincipalId] = useState(roles[0]?.id ?? "");

  const override = people.overrides.find(
    (o) =>
      o.channelId === channelId &&
      o.principalType === principalType &&
      o.principalId === principalId,
  );

  const previewMember =
    principalType === "MEMBER"
      ? people.members.find((m) => m.id === principalId)
      : people.members.find((m) => m.roleIds.includes(principalId)) ??
        people.members.find((m) => !m.isOwner);

  const effective =
    previewMember && channel
      ? effectiveChannelPermissions({
          roles: people.roles,
          member: previewMember,
          channel,
          overrides: people.overrides,
        })
      : null;

  const allowed = canManageRoles(persona) || persona === "owner";

  if (!channel) {
    return (
      <div className="mx-auto max-w-md px-4 py-16 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Channel unavailable
        </h1>
        <Link
          href={`/app/communities/${community.slug}/overview`}
          className={cn(
            buttonVariants({ variant: "link" }),
            "mt-4 text-glitch-accent",
          )}
        >
          Back
        </Link>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <p className="text-xs text-glitch-muted">
        <Link
          href={`/app/communities/${community.slug}/channels/${channel.id}`}
          className="text-glitch-accent hover:underline"
        >
          #{channel.name}
        </Link>{" "}
        · permissions
      </p>
      <h1 className="mt-1 font-display text-2xl font-semibold text-glitch-text">
        Channel overrides
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        Three-state INHERIT / ALLOW / DENY. No category-level overrides (D1).
        Effective preview is presentation-only.
      </p>

      {!allowed ? (
        <p className="mt-6 text-sm text-glitch-muted">Requires MANAGE_ROLES.</p>
      ) : (
        <>
          <div className="mt-6 flex flex-wrap gap-3">
            <select
              className="h-9 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
              value={principalType}
              onChange={(e) => {
                const t = e.target.value as "ROLE" | "MEMBER";
                setPrincipalType(t);
                setPrincipalId(
                  t === "ROLE"
                    ? roles[0]?.id ?? ""
                    : people.members[0]?.id ?? "",
                );
              }}
            >
              <option value="ROLE">Role</option>
              <option value="MEMBER">Member</option>
            </select>
            <select
              className="h-9 min-w-[10rem] rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
              value={principalId}
              onChange={(e) => setPrincipalId(e.target.value)}
            >
              {principalType === "ROLE"
                ? roles.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))
                : people.members.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.displayName}
                    </option>
                  ))}
            </select>
            <StatusBadge>{channel.visibility}</StatusBadge>
          </div>

          <div className="mt-6 space-y-6">
            {PERMISSION_GROUPS.map((g) => {
              const bits = PERMISSION_CATALOG.filter((p) => p.group === g.id);
              return (
                <section key={g.id}>
                  <h2 className="mb-2 text-xs font-medium tracking-wide text-glitch-muted uppercase">
                    {g.label}
                  </h2>
                  <ul className="space-y-2">
                    {bits.map((p) => {
                      const state = override?.bits[p.bit] ?? "INHERIT";
                      return (
                        <li
                          key={p.bit}
                          className="flex flex-wrap items-center gap-2 rounded-lg border border-glitch-border/50 px-3 py-2"
                        >
                          <span className="min-w-0 flex-1 text-sm text-glitch-text">
                            {p.label}
                          </span>
                          <div className="flex gap-1">
                            {STATES.map((st) => (
                              <button
                                key={st}
                                type="button"
                                className={cn(
                                  "rounded-md px-2 py-1 text-[10px] font-medium",
                                  state === st
                                    ? st === "DENY"
                                      ? "bg-red-500/20 text-red-300"
                                      : st === "ALLOW"
                                        ? "bg-emerald-500/20 text-emerald-300"
                                        : "bg-glitch-surface text-glitch-text"
                                    : "text-glitch-muted hover:bg-glitch-surface/50",
                                )}
                                onClick={() =>
                                  setOverrideBit(
                                    community.id,
                                    channel.id,
                                    principalType,
                                    principalId,
                                    p.bit as PermissionBit,
                                    st,
                                  )
                                }
                              >
                                {st}
                              </button>
                            ))}
                          </div>
                        </li>
                      );
                    })}
                  </ul>
                </section>
              );
            })}
          </div>

          {effective ? (
            <section className="mt-8 rounded-xl border border-glitch-border/70 p-4">
              <h2 className="font-display text-sm font-semibold text-glitch-text">
                Effective preview
                {previewMember ? ` · ${previewMember.displayName}` : ""}
              </h2>
              <p className="mt-1 text-xs text-glitch-muted">
                Base roles + overrides (deny wins). Not server authority.
              </p>
              <ul className="mt-3 flex flex-wrap gap-1">
                {[...effective.bits].slice(0, 12).map((b) => (
                  <li key={b}>
                    <StatusBadge tone="ok">{b}</StatusBadge>
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
        </>
      )}
    </div>
  );
}
