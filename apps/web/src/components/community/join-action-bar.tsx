"use client";

import Link from "next/link";
import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";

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
import { newIdempotencyKey, useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { useT } from "@/i18n/provider";
import { IdentityApiError } from "@/lib/api/errors";
import { bffKeys } from "@/lib/bff/query-keys";
import { getCommunityClient } from "@/lib/community/community-client";
import { joinCtaFor } from "@/lib/community/membership";
import { cn } from "@/lib/utils";

const CTA_KEY = {
  open: "open",
  join: "joinCta",
  request: "request",
  invite_required: "invite",
  pending: "pending",
  banned: "banned",
  full: "full",
} as const;

export function JoinActionBar({
  community,
  membership: known,
  layout = "bar",
}: {
  community: CommunityWorld;
  /** What the shell already knows about the caller's membership. */
  membership: MembershipStatus;
  /**
   * "bar": badges + CTA in one row. "hero": the CTA alone, large, for the
   * preview header; on phones it docks to the bottom of the screen.
   */
  layout?: "bar" | "hero";
}) {
  const { accessToken } = useCommunityAccessToken();
  const queryClient = useQueryClient();
  const t = useT();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);
  const [status, setStatus] = useState<MembershipStatus | null>(null);

  // The shell (refreshed over realtime when a request is approved) wins over the
  // local "pending" we set after submitting.
  const membership = known === "ACTIVE" ? known : (status ?? known);
  const cta = joinCtaFor(community, membership);
  const ctaLabel = t(`communityPage.join.${CTA_KEY[cta.kind]}`);
  const workspaceHref = `/app/communities/${community.slug}/workspace`;

  async function runJoin() {
    if (!accessToken) {
      setFeedback(t("communityPage.join.signIn"));
      setOpen(false);
      return;
    }
    setBusy(true);
    try {
      const out = await getCommunityClient().joinCommunity(accessToken, community.id, newIdempotencyKey());
      const pending = out.status === "PENDING";
      setStatus(pending ? "PENDING" : "ACTIVE");
      setFeedback(pending ? t("communityPage.join.submitted") : t("communityPage.join.joined"));
      // The rail and shell list the communities you belong to.
      void queryClient.invalidateQueries({ queryKey: bffKeys.shell });
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setFeedback(e && e.status < 500 && e.message ? e.message : t("communityPage.join.failed"));
    } finally {
      setBusy(false);
      setOpen(false);
    }
  }

  const hero = layout === "hero";
  const primary = cn(
    "bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90",
    hero && "h-11 rounded-xl px-6 text-[15px] font-semibold shadow-lg shadow-glitch-accent/20 max-sm:w-full",
  );

  return (
    <div
      className={cn(
        "flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between",
        hero &&
          "max-sm:fixed max-sm:inset-x-0 max-sm:bottom-14 max-sm:z-30 max-sm:border-t max-sm:border-glitch-border/70 max-sm:bg-glitch-bg/95 max-sm:p-3 max-sm:backdrop-blur-md sm:justify-end",
      )}
    >
      <div className={cn("flex flex-wrap gap-2", hero && "hidden")}>
        <StatusBadge tone="accent">{t(`communityPage.visibility.${community.visibility}`)}</StatusBadge>
        <StatusBadge>{t(`communityPage.policy.${community.joinPolicy}`)}</StatusBadge>
        {membership === "ACTIVE" ? <StatusBadge tone="ok">{t("communityPage.join.member")}</StatusBadge> : null}
        {membership === "PENDING" ? <StatusBadge tone="warn">{t("communityPage.join.pending")}</StatusBadge> : null}
        {membership === "BANNED" ? <StatusBadge tone="danger">{t("communityPage.join.banned")}</StatusBadge> : null}
      </div>

      <div className="flex flex-wrap items-center gap-2 max-sm:w-full">
        {cta.kind === "open" ? (
          <Link href={workspaceHref} className={cn(buttonVariants(), primary)}>
            {ctaLabel}
          </Link>
        ) : null}
        {cta.kind === "join" || cta.kind === "request" ? (
          <Button type="button" className={primary} onClick={() => setOpen(true)}>
            {ctaLabel}
          </Button>
        ) : null}
        {cta.kind === "invite_required" || cta.kind === "pending" || cta.kind === "banned" || cta.kind === "full" ? (
          <Button
            type="button"
            variant="outline"
            disabled
            className={cn("border-glitch-border", hero && "h-11 rounded-xl px-6 max-sm:w-full")}
          >
            {ctaLabel}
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
              {cta.kind === "request" ? t("communityPage.join.requestTitle") : t("communityPage.join.joinTitle")}
            </DialogTitle>
            <DialogDescription className="text-glitch-muted">
              {cta.kind === "request"
                ? t("communityPage.join.requestBody", { name: community.name })
                : t("communityPage.join.joinBody", { name: community.name })}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter className="gap-2">
            <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
              {t("common.cancel")}
            </Button>
            <Button
              type="button"
              className="bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
              disabled={busy}
              onClick={() => void runJoin()}
            >
              {busy ? t("communityPage.join.working") : t("communityPage.join.confirm")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
