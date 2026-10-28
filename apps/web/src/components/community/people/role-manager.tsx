"use client";

import { useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";

import { StatusBadge } from "@/components/community/status-badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type {
  CommunityRole,
  CommunityWorld,
  PermissionBit,
} from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { IdentityApiError } from "@/lib/api/errors";
import { bitStringFromPermissionBits } from "@/lib/community/bitstring";
import { getCommunityClient } from "@/lib/community/community-client";
import { isCommunityLive } from "@/lib/community/community-data-source";
import {
  roleDtoToView,
  roleViewToPatchBody,
} from "@/lib/community/mappers";
import {
  PERMISSION_CATALOG,
  PERMISSION_GROUPS,
} from "@/lib/community/permission-catalog";
import {
  actorTopPriority,
  canEditRole,
  canGrantBit,
  canManageRoles,
  capabilitiesFor,
} from "@/lib/community/permissions";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { cn } from "@/lib/utils";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function RoleManager({ community }: { community: CommunityWorld }) {
  const { live, accessToken, can, liveBits } = useLiveCommunityGate();
  if (live) {
    return (
      <LiveRoleManager
        community={community}
        accessToken={accessToken}
        allowed={can("MANAGE_ROLES")}
        actorBits={liveBits ?? []}
      />
    );
  }
  return <FixtureRoleManager community={community} />;
}

function LiveRoleManager({
  community,
  accessToken,
  allowed,
  actorBits,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
  allowed: boolean;
  actorBits: readonly PermissionBit[];
}) {
  const queryClient = useQueryClient();
  const [selectedId, setSelectedId] = useState("");
  const [name, setName] = useState("");
  const [compareIds, setCompareIds] = useState<string[]>([]);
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

  const roles = useMemo(() => {
    const items = (rolesQ.data?.items ?? []).map((r) =>
      roleDtoToView(r, community.id),
    );
    return [...items].sort((a, b) => b.priority - a.priority);
  }, [rolesQ.data?.items, community.id]);

  const selected =
    roles.find((r) => r.id === selectedId) ?? roles[0] ?? null;
  const actorBitSet = useMemo(() => new Set(actorBits), [actorBits]);
  const top = Number.MAX_SAFE_INTEGER;
  const editGate = selected
    ? canEditRole(top, selected)
    : { ok: false as const, reason: "" };

  async function refresh() {
    void queryClient.invalidateQueries({
      queryKey: communityQueryKeys.roles(community.id),
    });
  }

  async function onCreate() {
    if (!accessToken || !name.trim()) return;
    setBusy(true);
    setNotice(null);
    try {
      const created = await getCommunityClient().createRole(
        accessToken,
        community.id,
        {
          name: name.trim(),
          color_hex: "#38bdf8",
          allow_bits: bitStringFromPermissionBits([]),
          deny_bits: bitStringFromPermissionBits([]),
        },
      );
      setName("");
      setSelectedId(created.id);
      setNotice("Role created.");
      await refresh();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Create role failed.");
    } finally {
      setBusy(false);
    }
  }

  async function patchSelected(next: CommunityRole) {
    if (!accessToken) return;
    setBusy(true);
    setNotice(null);
    try {
      const updated = await getCommunityClient().patchRole(
        accessToken,
        community.id,
        next.id,
        roleViewToPatchBody(next),
      );
      setSelectedId(updated.id);
      setNotice("Role updated.");
      await refresh();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Update failed.");
    } finally {
      setBusy(false);
    }
  }

  async function onDelete(role: CommunityRole) {
    if (!accessToken) return;
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().deleteRole(
        accessToken,
        community.id,
        role.id,
        role.version,
      );
      setSelectedId("");
      setNotice("Role deleted.");
      await refresh();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Delete failed.");
    } finally {
      setBusy(false);
    }
  }

  async function onReorder(role: CommunityRole, dir: "up" | "down") {
    if (!accessToken || roles.length < 2) return;
    const ordered = [...roles];
    const idx = ordered.findIndex((r) => r.id === role.id);
    if (idx < 0) return;
    const j = dir === "up" ? idx - 1 : idx + 1;
    if (j < 0 || j >= ordered.length) return;
    const tmp = ordered[idx]!;
    ordered[idx] = ordered[j]!;
    ordered[j] = tmp;
    // priorities: higher first in list → assign descending
    const body = {
      roles: ordered.map((r, i) => ({
        role_id: r.id,
        priority: ordered.length - i,
        version: r.version,
      })),
    };
    setBusy(true);
    setNotice(null);
    try {
      await getCommunityClient().reorderRoles(
        accessToken,
        community.id,
        body,
      );
      setNotice("Roles reordered.");
      await refresh();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Reorder failed.");
    } finally {
      setBusy(false);
    }
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-lg px-4 py-16 text-center text-sm text-glitch-muted">
        Sign in to manage roles.
      </div>
    );
  }
  if (!allowed) {
    return (
      <div className="mx-auto max-w-lg px-4 py-16 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Roles
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">Requires MANAGE_ROLES.</p>
      </div>
    );
  }
  if (rolesQ.isLoading) {
    return (
      <div className="flex min-h-[40vh] items-center justify-center text-sm text-glitch-muted">
        Loading roles…
      </div>
    );
  }
  if (rolesQ.isError) {
    return (
      <div className="mx-auto max-w-lg px-4 py-16 text-center text-sm text-glitch-muted">
        {rolesQ.error instanceof Error
          ? rolesQ.error.message
          : "Failed to load roles."}
      </div>
    );
  }

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-4 px-4 py-6 lg:flex-row sm:px-6">
      <aside className="w-full shrink-0 lg:w-56">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Roles
        </h1>
        <p className="mt-1 mb-3 text-xs text-glitch-muted">
          Live #25–31. Priority matters.
        </p>
        <ul className="space-y-1">
          {roles.map((r) => (
            <li key={r.id}>
              <button
                type="button"
                className={cn(
                  "flex w-full items-center gap-2 rounded-lg px-2 py-2 text-left text-sm",
                  selected?.id === r.id
                    ? "bg-glitch-surface text-glitch-text"
                    : "text-glitch-muted hover:bg-glitch-surface/50",
                )}
                onClick={() => setSelectedId(r.id)}
              >
                <span
                  className="size-2.5 shrink-0 rounded-full"
                  style={{ backgroundColor: r.color }}
                  aria-hidden
                />
                <span className="min-w-0 flex-1 truncate">{r.name}</span>
                <span className="text-[10px] opacity-70">{r.priority}</span>
              </button>
            </li>
          ))}
        </ul>
        <div className="mt-3 flex gap-1">
          <Input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="New role"
            className="h-8"
          />
          <Button
            type="button"
            size="icon-sm"
            aria-label="Create role"
            disabled={busy}
            onClick={() => void onCreate()}
          >
            <Plus className="size-3.5" />
          </Button>
        </div>
      </aside>

      <div className="min-w-0 flex-1">
        {notice ? (
          <p className="mb-3 text-xs text-glitch-muted" role="status">
            {notice}
          </p>
        ) : null}
        {selected ? (
          <>
            <div className="mb-4 flex flex-wrap items-start justify-between gap-2">
              <div>
                <h2 className="font-display text-lg font-semibold text-glitch-text">
                  {selected.name}
                </h2>
                <div className="mt-1 flex flex-wrap gap-1">
                  {selected.isDefault ? <StatusBadge>Default</StatusBadge> : null}
                  {selected.isManaged ? (
                    <StatusBadge tone="warn">Managed</StatusBadge>
                  ) : null}
                </div>
              </div>
              <div className="flex gap-1">
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  className="border-glitch-border"
                  aria-label="Raise priority"
                  disabled={busy}
                  onClick={() => void onReorder(selected, "up")}
                >
                  <ArrowUp className="size-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  className="border-glitch-border"
                  aria-label="Lower priority"
                  disabled={busy}
                  onClick={() => void onReorder(selected, "down")}
                >
                  <ArrowDown className="size-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Delete role"
                  disabled={busy || !editGate.ok}
                  onClick={() => void onDelete(selected)}
                >
                  <Trash2 className="size-3.5" />
                </Button>
              </div>
            </div>

            {!editGate.ok ? (
              <p className="mb-4 rounded-lg border border-glitch-border/70 bg-glitch-surface/30 px-3 py-2 text-sm text-glitch-muted">
                Read-only: {editGate.reason}
              </p>
            ) : (
              <div className="mb-4 flex gap-2">
                <Input
                  defaultValue={selected.name}
                  key={selected.id + "-name"}
                  onBlur={(e) => {
                    const next = {
                      ...selected,
                      name: e.target.value,
                    };
                    void patchSelected(next);
                  }}
                  aria-label="Role name"
                />
                <Input
                  type="color"
                  className="h-8 w-14 p-1"
                  defaultValue={selected.color}
                  key={selected.id + "-color"}
                  onChange={(e) => {
                    void patchSelected({ ...selected, color: e.target.value });
                  }}
                  aria-label="Role color"
                />
              </div>
            )}

            <Tabs defaultValue="edit">
              <TabsList>
                <TabsTrigger value="edit">Permissions</TabsTrigger>
                <TabsTrigger value="members">Members</TabsTrigger>
                <TabsTrigger value="compare">Compare</TabsTrigger>
              </TabsList>
              <TabsContent value="edit" className="mt-4 space-y-6">
                {PERMISSION_GROUPS.map((g) => {
                  const bits = PERMISSION_CATALOG.filter((p) => p.group === g.id);
                  return (
                    <section key={g.id}>
                      <h3 className="mb-2 text-xs font-medium tracking-wide text-glitch-muted uppercase">
                        {g.label}
                      </h3>
                      <ul className="space-y-2">
                        {bits.map((p) => {
                          const checked = selected.allowBits.includes(p.bit);
                          const canToggle =
                            editGate.ok &&
                            canGrantBit(actorBitSet, p.bit) &&
                            !busy;
                          return (
                            <li
                              key={p.bit}
                              className="flex items-start gap-3 rounded-lg border border-glitch-border/50 px-3 py-2"
                            >
                              <input
                                type="checkbox"
                                className="mt-1"
                                checked={checked}
                                disabled={!canToggle}
                                aria-label={p.label}
                                onChange={() => {
                                  const nextBits: PermissionBit[] = checked
                                    ? selected.allowBits.filter(
                                        (b) => b !== p.bit,
                                      )
                                    : [...selected.allowBits, p.bit];
                                  void patchSelected({
                                    ...selected,
                                    allowBits: nextBits,
                                  });
                                }}
                              />
                              <span>
                                <span className="block text-sm text-glitch-text">
                                  {p.label}
                                </span>
                                <span className="block text-xs text-glitch-muted">
                                  {p.description}
                                </span>
                              </span>
                            </li>
                          );
                        })}
                      </ul>
                    </section>
                  );
                })}
              </TabsContent>
              <TabsContent value="members" className="mt-4">
                <LiveRoleMembersList
                  communityId={community.id}
                  roleId={selected.id}
                  accessToken={accessToken}
                />
              </TabsContent>
              <TabsContent value="compare" className="mt-4">
                <p className="mb-3 text-sm text-glitch-muted">
                  Select up to three roles to compare grants.
                </p>
                <div className="mb-4 flex flex-wrap gap-2">
                  {roles.map((r) => {
                    const on = compareIds.includes(r.id);
                    return (
                      <Button
                        key={r.id}
                        type="button"
                        size="sm"
                        variant={on ? "default" : "outline"}
                        className={!on ? "border-glitch-border" : undefined}
                        onClick={() =>
                          setCompareIds((ids) =>
                            on
                              ? ids.filter((id) => id !== r.id)
                              : ids.length < 3
                                ? [...ids, r.id]
                                : ids,
                          )
                        }
                      >
                        {r.name}
                      </Button>
                    );
                  })}
                </div>
                {compareIds.length > 0 ? (
                  <div className="overflow-x-auto">
                    <table className="w-full min-w-[28rem] text-left text-xs">
                      <thead>
                        <tr className="border-b border-glitch-border">
                          <th className="py-2 pr-2 font-medium text-glitch-muted">
                            Permission
                          </th>
                          {compareIds.map((id) => {
                            const r = roles.find((x) => x.id === id);
                            return (
                              <th key={id} className="py-2 px-2 text-glitch-text">
                                {r?.name}
                              </th>
                            );
                          })}
                        </tr>
                      </thead>
                      <tbody>
                        {PERMISSION_CATALOG.map((p) => (
                          <tr
                            key={p.bit}
                            className="border-b border-glitch-border/40"
                          >
                            <td className="py-1.5 pr-2 text-glitch-muted">
                              {p.label}
                            </td>
                            {compareIds.map((id) => {
                              const r = roles.find((x) => x.id === id);
                              const has = r?.allowBits.includes(p.bit);
                              return (
                                <td key={id} className="px-2 py-1.5 text-center">
                                  {has ? "✓" : "—"}
                                </td>
                              );
                            })}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                ) : null}
              </TabsContent>
            </Tabs>
          </>
        ) : null}
      </div>
    </div>
  );
}

function LiveRoleMembersList({
  communityId,
  roleId,
  accessToken,
}: {
  communityId: string;
  roleId: string;
  accessToken: string | undefined;
}) {
  const q = useQuery({
    queryKey: communityQueryKeys.roleMembers(communityId, roleId),
    queryFn: async () => {
      if (!accessToken) throw new Error("Sign in required");
      return getCommunityClient().listRoleMembers(
        accessToken,
        communityId,
        roleId,
        { limit: 50 },
      );
    },
    enabled: Boolean(accessToken) && Boolean(roleId),
  });

  if (q.isLoading) {
    return <p className="text-sm text-glitch-muted">Loading role members…</p>;
  }
  if (q.isError) {
    return (
      <p className="text-sm text-glitch-muted">
        {q.error instanceof Error ? q.error.message : "Failed to load #32."}
      </p>
    );
  }

  const items = q.data?.items ?? [];
  if (items.length === 0) {
    return (
      <p className="text-sm text-glitch-muted">
        No members hold this role yet (#32).
      </p>
    );
  }

  return (
    <ul className="divide-y divide-glitch-border/50 rounded-lg border border-glitch-border/70">
      {items.map((m) => (
        <li
          key={`${m.membership_id}-${m.user_id}`}
          className="flex items-center justify-between gap-2 px-3 py-2 text-sm"
        >
          <span className="font-mono text-xs text-glitch-text">
            {m.user_id.slice(0, 8)}…
          </span>
          <span className="text-xs text-glitch-muted">
            granted {new Date(m.granted_at).toLocaleDateString()}
            {m.expires_at
              ? ` · expires ${new Date(m.expires_at).toLocaleDateString()}`
              : ""}
          </span>
        </li>
      ))}
    </ul>
  );
}

function FixtureRoleManager({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensureBundle = useCommunityPeopleStore((s) => s.ensureBundle);
  const createRole = useCommunityPeopleStore((s) => s.createRole);
  const updateRoleBits = useCommunityPeopleStore((s) => s.updateRoleBits);
  const renameRole = useCommunityPeopleStore((s) => s.renameRole);
  const deleteRole = useCommunityPeopleStore((s) => s.deleteRole);
  const moveRoleStep = useCommunityPeopleStore((s) => s.moveRoleStep);
  const lastNotice = useCommunityPeopleStore((s) => s.lastNotice);

  const bundle = ensureBundle(community.id);
  const roles = useMemo(
    () => [...bundle.roles].sort((a, b) => b.priority - a.priority),
    [bundle.roles],
  );
  const [selectedId, setSelectedId] = useState(roles[0]?.id ?? "");
  const selected = roles.find((r) => r.id === selectedId) ?? roles[0];
  const [name, setName] = useState("");
  const [compareIds, setCompareIds] = useState<string[]>([]);

  const actorBits = capabilitiesFor(persona);
  const top = actorTopPriority(
    bundle.roles,
    persona === "moderator"
      ? bundle.roles.filter((r) => r.name === "Moderator").map((r) => r.id)
      : [],
    persona === "owner",
  );
  const allowed = canManageRoles(persona) || persona === "owner";
  const editGate = selected ? canEditRole(top, selected) : { ok: false as const, reason: "" };

  if (!allowed) {
    return (
      <div className="mx-auto max-w-lg px-4 py-16 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Roles
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          Requires MANAGE_ROLES
          {isCommunityLive()
            ? "."
            : ". Switch preview persona to Owner."}
        </p>
      </div>
    );
  }

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-4 px-4 py-6 lg:flex-row sm:px-6">
      <aside className="w-full shrink-0 lg:w-56">
        <h1 className="font-display text-xl font-semibold text-glitch-text">Roles</h1>
        <p className="mt-1 mb-3 text-xs text-glitch-muted">
          Priority matters. You cannot edit equal/higher roles.
        </p>
        <ul className="space-y-1">
          {roles.map((r) => (
            <li key={r.id}>
              <button
                type="button"
                className={cn(
                  "flex w-full items-center gap-2 rounded-lg px-2 py-2 text-left text-sm",
                  selected?.id === r.id
                    ? "bg-glitch-surface text-glitch-text"
                    : "text-glitch-muted hover:bg-glitch-surface/50",
                )}
                onClick={() => setSelectedId(r.id)}
              >
                <span
                  className="size-2.5 shrink-0 rounded-full"
                  style={{ backgroundColor: r.color }}
                  aria-hidden
                />
                <span className="min-w-0 flex-1 truncate">{r.name}</span>
                <span className="text-[10px] opacity-70">{r.priority}</span>
              </button>
            </li>
          ))}
        </ul>
        <div className="mt-3 flex gap-1">
          <Input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="New role"
            className="h-8"
          />
          <Button
            type="button"
            size="icon-sm"
            aria-label="Create role"
            onClick={() => {
              createRole(community.id, {
                name,
                color: "#38bdf8",
                actorTopPriority: top,
                actorBits: [...actorBits],
              });
              setName("");
            }}
          >
            <Plus className="size-3.5" />
          </Button>
        </div>
      </aside>

      <div className="min-w-0 flex-1">
        {lastNotice ? (
          <p className="mb-3 text-xs text-glitch-muted" role="status">
            {lastNotice}
          </p>
        ) : null}
        {selected ? (
          <>
            <div className="mb-4 flex flex-wrap items-start justify-between gap-2">
              <div>
                <h2 className="font-display text-lg font-semibold text-glitch-text">
                  {selected.name}
                </h2>
                <div className="mt-1 flex flex-wrap gap-1">
                  {selected.isDefault ? (
                    <StatusBadge>Default</StatusBadge>
                  ) : null}
                  {selected.isManaged ? (
                    <StatusBadge tone="warn">Managed</StatusBadge>
                  ) : null}
                  <StatusBadge>~{selected.memberCountApprox} members</StatusBadge>
                </div>
              </div>
              <div className="flex gap-1">
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  className="border-glitch-border"
                  aria-label="Raise priority"
                  onClick={() =>
                    moveRoleStep(community.id, selected.id, "up", top)
                  }
                >
                  <ArrowUp className="size-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  className="border-glitch-border"
                  aria-label="Lower priority"
                  onClick={() =>
                    moveRoleStep(community.id, selected.id, "down", top)
                  }
                >
                  <ArrowDown className="size-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Delete role"
                  onClick={() => deleteRole(community.id, selected.id, top)}
                >
                  <Trash2 className="size-3.5" />
                </Button>
              </div>
            </div>

            {!editGate.ok ? (
              <p className="mb-4 rounded-lg border border-glitch-border/70 bg-glitch-surface/30 px-3 py-2 text-sm text-glitch-muted">
                Read-only: {editGate.reason}
              </p>
            ) : (
              <div className="mb-4 flex gap-2">
                <Input
                  defaultValue={selected.name}
                  key={selected.id + "-name"}
                  onBlur={(e) =>
                    renameRole(
                      community.id,
                      selected.id,
                      e.target.value,
                      selected.color,
                      top,
                    )
                  }
                  aria-label="Role name"
                />
                <Input
                  type="color"
                  className="h-8 w-14 p-1"
                  defaultValue={selected.color}
                  key={selected.id + "-color"}
                  onChange={(e) =>
                    renameRole(
                      community.id,
                      selected.id,
                      selected.name,
                      e.target.value,
                      top,
                    )
                  }
                  aria-label="Role color"
                />
              </div>
            )}

            <Tabs defaultValue="edit">
              <TabsList>
                <TabsTrigger value="edit">Permissions</TabsTrigger>
                <TabsTrigger value="compare">Compare</TabsTrigger>
              </TabsList>
              <TabsContent value="edit" className="mt-4 space-y-6">
                {PERMISSION_GROUPS.map((g) => {
                  const bits = PERMISSION_CATALOG.filter((p) => p.group === g.id);
                  return (
                    <section key={g.id}>
                      <h3 className="mb-2 text-xs font-medium tracking-wide text-glitch-muted uppercase">
                        {g.label}
                      </h3>
                      <ul className="space-y-2">
                        {bits.map((p) => {
                          const checked = selected.allowBits.includes(p.bit);
                          const canToggle =
                            editGate.ok && canGrantBit(actorBits, p.bit);
                          return (
                            <li
                              key={p.bit}
                              className="flex items-start gap-3 rounded-lg border border-glitch-border/50 px-3 py-2"
                            >
                              <input
                                type="checkbox"
                                className="mt-1"
                                checked={checked}
                                disabled={!canToggle}
                                aria-label={p.label}
                                onChange={() => {
                                  const next: PermissionBit[] = checked
                                    ? selected.allowBits.filter((b) => b !== p.bit)
                                    : [...selected.allowBits, p.bit];
                                  updateRoleBits(
                                    community.id,
                                    selected.id,
                                    next,
                                    top,
                                    [...actorBits],
                                  );
                                }}
                              />
                              <span>
                                <span className="block text-sm text-glitch-text">
                                  {p.label}
                                </span>
                                <span className="block text-xs text-glitch-muted">
                                  {p.description}
                                </span>
                              </span>
                            </li>
                          );
                        })}
                      </ul>
                    </section>
                  );
                })}
              </TabsContent>
              <TabsContent value="compare" className="mt-4">
                <p className="mb-3 text-sm text-glitch-muted">
                  Select up to three roles to compare grants.
                </p>
                <div className="mb-4 flex flex-wrap gap-2">
                  {roles.map((r) => {
                    const on = compareIds.includes(r.id);
                    return (
                      <Button
                        key={r.id}
                        type="button"
                        size="sm"
                        variant={on ? "default" : "outline"}
                        className={!on ? "border-glitch-border" : undefined}
                        onClick={() =>
                          setCompareIds((ids) =>
                            on
                              ? ids.filter((id) => id !== r.id)
                              : ids.length < 3
                                ? [...ids, r.id]
                                : ids,
                          )
                        }
                      >
                        {r.name}
                      </Button>
                    );
                  })}
                </div>
                {compareIds.length > 0 ? (
                  <div className="overflow-x-auto">
                    <table className="w-full min-w-[28rem] text-left text-xs">
                      <thead>
                        <tr className="border-b border-glitch-border">
                          <th className="py-2 pr-2 font-medium text-glitch-muted">
                            Permission
                          </th>
                          {compareIds.map((id) => {
                            const r = roles.find((x) => x.id === id);
                            return (
                              <th key={id} className="py-2 px-2 text-glitch-text">
                                {r?.name}
                              </th>
                            );
                          })}
                        </tr>
                      </thead>
                      <tbody>
                        {PERMISSION_CATALOG.map((p) => (
                          <tr
                            key={p.bit}
                            className="border-b border-glitch-border/40"
                          >
                            <td className="py-1.5 pr-2 text-glitch-muted">
                              {p.label}
                            </td>
                            {compareIds.map((id) => {
                              const r = roles.find((x) => x.id === id);
                              const has = r?.allowBits.includes(p.bit);
                              return (
                                <td key={id} className="px-2 py-1.5 text-center">
                                  {has ? "✓" : "—"}
                                </td>
                              );
                            })}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                ) : null}
              </TabsContent>
            </Tabs>
          </>
        ) : null}
      </div>
    </div>
  );
}
