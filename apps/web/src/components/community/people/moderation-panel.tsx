"use client";

import { useState } from "react";

import { Button } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import {
  canKickMembers,
  canModerateMembers,
} from "@/lib/community/permissions";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function ModerationPanel({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensureBundle = useCommunityPeopleStore((s) => s.ensureBundle);
  const timeoutMember = useCommunityPeopleStore((s) => s.timeoutMember);
  const kickMember = useCommunityPeopleStore((s) => s.kickMember);
  const lastNotice = useCommunityPeopleStore((s) => s.lastNotice);
  const bundle = ensureBundle(community.id);
  const [memberId, setMemberId] = useState(
    bundle.members.find((m) => m.status === "ACTIVE" && !m.isOwner)?.id ?? "",
  );
  const actorIsOwner = persona === "owner";

  const canAct =
    canModerateMembers(persona) || canKickMembers(persona) || actorIsOwner;

  return (
    <div className="mx-auto max-w-xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Moderation
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        Timeout and kick for active non-owner members. Owner is protected. Ban
        list lives under Settings → Bans.
      </p>
      {!canAct ? (
        <p className="mt-6 text-sm text-glitch-muted">
          Requires MODERATE_MEMBERS or KICK_MEMBERS.
        </p>
      ) : (
        <div className="mt-6 space-y-4">
          <label className="grid gap-1 text-xs text-glitch-muted">
            Member
            <select
              className="h-9 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
              value={memberId}
              onChange={(e) => setMemberId(e.target.value)}
            >
              {bundle.members
                .filter((m) => m.status === "ACTIVE")
                .map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.displayName}
                    {m.isOwner ? " (owner)" : ""}
                  </option>
                ))}
            </select>
          </label>
          <div className="flex flex-wrap gap-2">
            {canModerateMembers(persona) || actorIsOwner ? (
              <Button
                type="button"
                variant="outline"
                className="border-glitch-border"
                onClick={() => {
                  const until = new Date(
                    Date.now() + 24 * 60 * 60 * 1000,
                  ).toISOString();
                  timeoutMember(community.id, memberId, until, actorIsOwner);
                }}
              >
                Timeout 24h
              </Button>
            ) : null}
            {canKickMembers(persona) || actorIsOwner ? (
              <Button
                type="button"
                variant="outline"
                className="border-glitch-border"
                onClick={() =>
                  kickMember(community.id, memberId, actorIsOwner)
                }
              >
                Kick
              </Button>
            ) : null}
          </div>
          {lastNotice ? (
            <p className="text-xs text-glitch-muted" role="status">
              {lastNotice}
            </p>
          ) : null}
        </div>
      )}
    </div>
  );
}
