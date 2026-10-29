"use client";

import { useState } from "react";

import { StatusBadge } from "@/components/community/status-badge";
import type { CommunityWorld, WorkspacePersonaKind } from "@/data/community/types";
import { visibleChannels } from "@/lib/community/channel-tree";
import { effectiveChannelPermissions } from "@/lib/community/effective-permissions";
import {
  canSendInChannel,
  canViewChannel,
  WORKSPACE_PERSONAS,
} from "@/lib/community/permissions";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function PermissionSimulator({
  community,
}: {
  community: CommunityWorld;
}) {
  const ensurePeople = useCommunityPeopleStore((s) => s.ensureBundle);
  const ensureWorkspace = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const people = ensurePeople(community.id);
  const workspace = ensureWorkspace(community.id);

  const [persona, setPersona] = useState<WorkspacePersonaKind>("member");
  const channels = workspace.channels.filter((c) => c.state !== "DELETED");
  const [channelId, setChannelId] = useState(
    channels.find((c) => c.slug === "general")?.id ?? channels[0]?.id ?? "",
  );

  const sampleMember =
    persona === "owner"
      ? people.members.find((m) => m.isOwner) ?? people.members[0]
      : persona === "moderator"
        ? people.members.find((m) =>
            m.roleIds.some((id) =>
              people.roles.find((r) => r.id === id && r.name === "Moderator"),
            ),
          ) ?? people.members.find((m) => !m.isOwner)
        : people.members.find((m) => !m.isOwner && m.status === "ACTIVE");

  const channel = channels.find((c) => c.id === channelId);
  const visible = visibleChannels(workspace, (ch) =>
    canViewChannel(persona, ch),
  );

  const effective =
    sampleMember && channel
      ? effectiveChannelPermissions({
          roles: people.roles,
          member: sampleMember,
          channel,
          overrides: people.overrides,
        })
      : null;

  const denied: string[] = [];
  const allowed: string[] = [];
  if (channel) {
    if (canViewChannel(persona, channel)) allowed.push("Open channel");
    else denied.push("Open channel — no VIEW_CHANNEL / private");
    if (canSendInChannel(persona, channel)) allowed.push("Send message");
    else denied.push("Send message — archived, muted, or missing SEND_*");
  }

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Permission simulator
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        View-as preview for sample data only. This is not a production authz check
        and never modifies real Identity sessions.
      </p>

      <div className="mt-6 grid gap-3 sm:grid-cols-2">
        <label className="grid gap-1 text-xs text-glitch-muted">
          Persona
          <select
            className="h-9 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
            value={persona}
            onChange={(e) =>
              setPersona(e.target.value as WorkspacePersonaKind)
            }
          >
            {WORKSPACE_PERSONAS.filter((p) => p.kind !== "visitor").map((p) => (
              <option key={p.kind} value={p.kind}>
                {p.label}
              </option>
            ))}
          </select>
        </label>
        <label className="grid gap-1 text-xs text-glitch-muted">
          Channel
          <select
            className="h-9 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
            value={channelId}
            onChange={(e) => setChannelId(e.target.value)}
          >
            {channels.map((c) => (
              <option key={c.id} value={c.id}>
                #{c.name} ({c.visibility})
              </option>
            ))}
          </select>
        </label>
      </div>

      <section className="mt-8">
        <h2 className="font-display text-sm font-semibold text-glitch-text">
          Visible channels
        </h2>
        <ul className="mt-2 flex flex-wrap gap-1.5">
          {visible.map((c) => (
            <li key={c.id}>
              <StatusBadge>#{c.name}</StatusBadge>
            </li>
          ))}
        </ul>
      </section>

      <section className="mt-6 grid gap-4 sm:grid-cols-2">
        <div>
          <h2 className="mb-2 text-xs font-medium text-glitch-muted uppercase">
            Allowed
          </h2>
          <ul className="space-y-1 text-sm text-glitch-text">
            {allowed.map((a) => (
              <li key={a}>✓ {a}</li>
            ))}
            {allowed.length === 0 ? (
              <li className="text-glitch-muted">None for this selection.</li>
            ) : null}
          </ul>
        </div>
        <div>
          <h2 className="mb-2 text-xs font-medium text-glitch-muted uppercase">
            Denied / why
          </h2>
          <ul className="space-y-1 text-sm text-glitch-muted">
            {denied.map((d) => (
              <li key={d}>✗ {d}</li>
            ))}
            {effective
              ? Object.entries(effective.notes)
                  .slice(0, 6)
                  .map(([bit, note]) => (
                    <li key={bit}>
                      {bit}: {note}
                    </li>
                  ))
              : null}
          </ul>
        </div>
      </section>
    </div>
  );
}
