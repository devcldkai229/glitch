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
import type { CommunityWorld, MembershipStatus } from "@/data/community/types";
import {
  newIdempotencyKey,
  useCommunityAccessToken,
} from "@/hooks/use-community-access-token";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { joinCtaFor } from "@/lib/community/membership";
import { cn } from "@/lib/utils";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

export function JoinActionBar({
  community,
  liveMembership,
}: {
  community: CommunityWorld;
  /** When live hydrate already knows membership */
  liveMembership?: MembershipStatus;
}) {
  const live = isCommunityLive();
  const { accessToken } = useCommunityAccessToken();
  const membershipStore = useCommunityPreviewStore((s) =>
    s.membershipOf(community.id),
  );
  const join = useCommunityPreviewStore((s) => s.join);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);
  const [liveStatus, setLiveStatus] = useState<MembershipStatus | null>(null);

  const membership =
    liveStatus ?? liveMembership ?? (live ? "NONE" : membershipStore);
  const cta = joinCtaFor(community, membership);

  const workspaceHref = `/app/communities/${community.slug}/workspace`;

  async function runJoin() {
    if (!live) {
      const result = join(community.id);
      setFeedback(result.message);
      setOpen(false);
      return;
    }
    if (!accessToken) {
      setFeedback("Sign in to join this community.");
      setOpen(false);
      return;
    }
    setBusy(true);
    try {
      const out = await getCommunityClient().joinCommunity(
        accessToken,
        community.id,
        newIdempotencyKey(),
      );
      const status = (out.status as MembershipStatus) || "ACTIVE";
      setLiveStatus(status === "PENDING" ? "PENDING" : "ACTIVE");
      setFeedback(
        status === "PENDING"
          ? "Join request submitted."
          : "You joined the community.",
      );
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setFeedback(e?.message ?? "Join failed.");
    } finally {
      setBusy(false);
      setOpen(false);
    }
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
              {live
                ? cta.kind === "request"
                  ? `Hosts of ${community.name} will review your request.`
                  : `Join ${community.name} with your signed-in account.`
                : cta.kind === "request"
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
              disabled={busy}
              onClick={() => void runJoin()}
            >
              {busy ? "Working…" : "Confirm"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
