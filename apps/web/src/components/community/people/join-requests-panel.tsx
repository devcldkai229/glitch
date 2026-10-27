"use client";

import { Inbox } from "lucide-react";

import { Button } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { canManageMembersBit } from "@/lib/community/permissions";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function JoinRequestsPanel({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensureBundle = useCommunityPeopleStore((s) => s.ensureBundle);
  const approveJoin = useCommunityPeopleStore((s) => s.approveJoin);
  const rejectJoin = useCommunityPeopleStore((s) => s.rejectJoin);
  const bundle = ensureBundle(community.id);
  const pending = bundle.joinRequests.filter((j) => j.status === "PENDING");
  const allowed = canManageMembersBit(persona) || persona === "owner";

  return (
    <div className="mx-auto max-w-2xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Join requests
      </h1>
      <p className="mt-2 text-sm text-glitch-muted">
        {community.joinPolicy === "APPROVAL"
          ? "Local preview queue for APPROVAL communities."
          : "This community does not use APPROVAL join policy — queue stays empty."}
      </p>

      {!allowed ? (
        <p className="mt-6 text-sm text-glitch-muted">
          Requires MANAGE_MEMBERS. Switch persona to Owner or Moderator (Orbit).
        </p>
      ) : null}

      {pending.length === 0 ? (
        <div className="mt-12 flex flex-col items-center text-center">
          <Inbox className="mb-3 size-10 text-glitch-muted/70" aria-hidden />
          <p className="font-display text-lg text-glitch-text">All clear</p>
          <p className="mt-1 max-w-sm text-sm text-glitch-muted">
            No pending requests in this preview. Try Orbit AI for sample applicants.
          </p>
        </div>
      ) : (
        <ul className="mt-6 space-y-3">
          {pending.map((j) => (
            <li
              key={j.id}
              className="flex flex-wrap items-center gap-3 rounded-xl border border-glitch-border/70 px-4 py-3"
            >
              <span className="flex size-9 items-center justify-center rounded-full bg-glitch-surface font-display text-xs">
                {j.lettermark}
              </span>
              <div className="min-w-0 flex-1">
                <p className="font-medium text-glitch-text">{j.displayName}</p>
                <p className="text-xs text-glitch-muted">
                  @{j.handle} · {new Date(j.submittedAt).toLocaleString()}
                </p>
              </div>
              {allowed ? (
                <div className="flex gap-2">
                  <Button
                    type="button"
                    size="sm"
                    onClick={() => approveJoin(community.id, j.id)}
                  >
                    Approve
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="border-glitch-border"
                    onClick={() => rejectJoin(community.id, j.id)}
                  >
                    Reject
                  </Button>
                </div>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
