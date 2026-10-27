"use client";

import { useMemo, useState } from "react";
import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";

import { StatusBadge } from "@/components/community/status-badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { CommunityWorld, PermissionBit } from "@/data/community/types";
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
import { cn } from "@/lib/utils";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function RoleManager({ community }: { community: CommunityWorld }) {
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
          Requires MANAGE_ROLES. Switch preview persona to Owner.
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
