"use client";

import Link from "next/link";
import { useState } from "react";

import { StatusBadge } from "@/components/community/status-badge";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { CommunityWorld } from "@/data/community/types";
import { joinCtaFor } from "@/lib/community/membership";
import { cn } from "@/lib/utils";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

export function JoinActionBar({ community }: { community: CommunityWorld }) {
  const membership = useCommunityPreviewStore((s) => s.membershipOf(community.id));
  const join = useCommunityPreviewStore((s) => s.join);
  const [open, setOpen] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);
  const cta = joinCtaFor(community, membership);

  const workspaceHref = `/app/communities/${community.slug}/workspace`;

  function runJoin() {
    const result = join(community.id);
    setFeedback(result.message);
    setOpen(false);
  }

  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div className="flex flex-wrap gap-2">
        <StatusBadge tone="accent">{community.visibility}</StatusBadge>
        <StatusBadge>{community.joinPolicy.replaceAll("_", " ")}</StatusBadge>
        {membership === "ACTIVE" ? <StatusBadge tone="ok">Member</StatusBadge> : null}
        {membership === "PENDING" ? <StatusBadge tone="warn">Pending</StatusBadge> : null}
        {membership === "BANNED" ? <StatusBadge tone="danger">Banned</StatusBadge> : null}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {cta.kind === "open" ? (
          <Link
            href={workspaceHref}
            className={cn(
              buttonVariants(),
              "bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90",
            )}
          >
            {cta.label}
          </Link>
        ) : null}
        {cta.kind === "join" || cta.kind === "request" ? (
          <Button
            type="button"
            className="bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
            onClick={() => setOpen(true)}
          >
            {cta.label}
          </Button>
        ) : null}
        {cta.kind === "invite_required" ||
        cta.kind === "pending" ||
        cta.kind === "banned" ||
        cta.kind === "full" ? (
          <Button type="button" variant="outline" disabled className="border-glitch-border">
            {cta.label}
          </Button>
        ) : null}
      </div>

      {feedback ? (
        <p className="w-full text-sm text-glitch-muted" role="status">
          {feedback}
        </p>
      ) : null}

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="border-glitch-border bg-glitch-surface text-glitch-text sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="font-display">
              {cta.kind === "request" ? "Request to join?" : "Join community?"}
            </DialogTitle>
            <DialogDescription className="text-glitch-muted">
              {cta.kind === "request"
                ? `Hosts of ${community.name} will review your request. This is a local preview — nothing is sent to the server.`
                : `You will join ${community.name} in this preview session only. Refresh clears local state.`}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter className="gap-2">
            <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
              Cancel
            </Button>
            <Button
              type="button"
              className="bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
              onClick={runJoin}
            >
              Confirm
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
