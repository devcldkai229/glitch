"use client";

import { AtSign, Check, Crown, CreditCard, MailOpen, MessageCircle, NotebookPen, Radio, Reply, ShieldAlert, Trash2, UserCheck, UserPlus, X } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { UserAvatar } from "@/components/common/user-avatar";
import { Button } from "@/components/ui/button";
import { useShell } from "@/hooks/bff/use-shell";
import { fetchTarget, useNotificationActions } from "@/hooks/notification/use-live-notifications";
import { useFriendActions, useFriendRelation, useOpenDM } from "@/hooks/social/use-social";
import { BffError } from "@/lib/bff/client";
import { relativeTime, type LiveNotification } from "@/lib/notification/live";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

const TYPE_ICON = {
  MENTION: { icon: AtSign, tone: "bg-glitch-mention text-white" },
  REPLY: { icon: Reply, tone: "bg-glitch-accent text-white" },
  INVITE: { icon: UserPlus, tone: "bg-glitch-success text-white" },
  SYSTEM: { icon: ShieldAlert, tone: "bg-glitch-surface-2 text-glitch-text" },
  FRIEND_REQUEST: { icon: UserPlus, tone: "bg-glitch-accent text-white" },
  FRIEND_ACCEPTED: { icon: UserCheck, tone: "bg-glitch-success text-white" },
  DIRECT_MESSAGE: { icon: MessageCircle, tone: "bg-glitch-accent text-white" },
  LIVE_STARTED: { icon: Radio, tone: "bg-glitch-danger text-white" },
  PAYMENT: { icon: CreditCard, tone: "bg-glitch-success text-white" },
  MEETING_NOTES: { icon: NotebookPen, tone: "bg-glitch-accent text-white" },
} as const;

/**
 * One notification: who (avatar with a type badge), what (headline), a short
 * preview, when. Click opens the message after the service rechecks access.
 */
export function LiveNotificationRow({ n, compact = false, onNavigate }: { n: LiveNotification; compact?: boolean; onNavigate?: () => void }) {
  const t = useT();
  const router = useRouter();
  const { markRead, hide } = useNotificationActions();
  const shell = useShell();
  const [opening, setOpening] = useState(false);
  const openDM = useOpenDM();
  const { accept, remove } = useFriendActions();
  // Inline answer to a friend request; the relation tells whether it is still pending.
  const relation = useFriendRelation(n.type === "FRIEND_REQUEST" ? n.actorId : null);
  const pendingRequest = n.type === "FRIEND_REQUEST" && relation.data?.relation === "INCOMING";
  const meta = TYPE_ICON[n.type];
  const Icon = n.type === "SYSTEM" && n.preview === null && n.headline === t("notif.ownership", { where: n.communityName ?? t("notif.aCommunity") }) ? Crown : meta.icon;

  async function open() {
    if (!n.read) markRead.mutate(n.id);
    // Friend events open the Friends page (request) or the DM with them (accepted).
    if (n.type === "FRIEND_REQUEST") {
      onNavigate?.();
      router.push("/app/messages/friends");
      return;
    }
    // A friend went live: open the watch page (Broadcast Control decides access).
    if (n.type === "LIVE_STARTED" && n.objectId) {
      onNavigate?.();
      router.push(`/app/live/${n.objectId}`);
      return;
    }
    // Payments open where the money was for: the wallet (Live) or the plan.
    if (n.type === "PAYMENT") {
      onNavigate?.();
      router.push(n.paymentPurpose === "SUBSCRIPTION" ? "/app/membership/personal" : "/app/live");
      return;
    }
    // Meeting notes open the report; Voice Memory rechecks access there.
    if (n.type === "MEETING_NOTES" && n.objectId) {
      onNavigate?.();
      router.push(`/app/meetings/${n.objectId}`);
      return;
    }
    // AI-5 daily digest: Catch-up rechecks access to each community there.
    if (n.systemCode === "catchup.digest_ready") {
      onNavigate?.();
      router.push(n.digestDate ? `/app/catchup/daily?date=${n.digestDate}` : "/app/catchup/daily");
      return;
    }
    if (n.type === "FRIEND_ACCEPTED" && n.actorId) {
      onNavigate?.();
      openDM.mutate(n.actorId);
      return;
    }
    if (!n.channelId && !n.communityId) return;
    setOpening(true);
    try {
      const t = await fetchTarget(n.id);
      const community = shell.data?.communities?.find((c) => c.id === t.community_id);
      const slug = community?.slug ?? t.community_id;
      if (!slug) return;
      onNavigate?.();
      router.push(
        n.systemCode === "member.join_requested"
          ? `/app/communities/${encodeURIComponent(slug)}/settings/join-requests`
          : n.systemCode === "member.join_approved"
            ? `/app/communities/${encodeURIComponent(slug)}/workspace`
            : t.channel_id
            ? `/app/communities/${encodeURIComponent(slug)}/channels/${t.channel_id}${t.message_id ? `#msg-${t.message_id}` : ""}`
            : `/app/communities/${encodeURIComponent(slug)}`,
      );
    } catch (err) {
      toast.error(err instanceof BffError && err.status === 404 ? t("notif.gone") : t("notif.openFailed"));
    } finally {
      setOpening(false);
    }
  }

  return (
    <article
      className={cn(
        "group relative flex gap-3 rounded-xl transition-colors",
        compact ? "px-2.5 py-2.5" : "px-3 py-3 sm:px-4",
        n.read ? "hover:bg-glitch-surface-2/60" : "bg-glitch-accent/[0.06] hover:bg-glitch-accent/10",
      )}
    >
      <span className="relative mt-0.5 flex size-fit shrink-0 self-start">
        <UserAvatar name={n.actor?.displayName ?? n.communityName ?? "GLITCH"} dicebearSeed={n.actor?.avatarSeed} size={compact ? "sm" : "md"} />
        <span aria-hidden className={cn("absolute -right-1 -bottom-1 grid size-4.5 place-items-center rounded-full ring-2 ring-glitch-surface", meta.tone)}>
          <Icon className="size-2.5" strokeWidth={3} />
        </span>
      </span>
      <button type="button" onClick={() => void open()} disabled={opening} className="min-w-0 flex-1 text-left outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent/50 rounded-md">
        <p className={cn("text-sm leading-snug text-glitch-text", !n.read && "font-semibold")}>{n.headline}</p>
        {n.preview ? (
          <p className="mt-1 line-clamp-2 rounded-md border-l-2 border-glitch-border bg-glitch-surface-2/50 px-2 py-1 text-[13px] text-glitch-muted">{n.preview}</p>
        ) : null}
        <p className="mt-1 text-xs text-glitch-muted">
          <time dateTime={n.createdAt}>{relativeTime(n.createdAt)}</time>
          {n.type === "FRIEND_REQUEST" && relation.data && !pendingRequest ? (
            <span className="ml-2">· {relation.data.relation === "FRIENDS" ? t("social.isFriend") : t("social.errGone")}</span>
          ) : null}
        </p>
      </button>
      {pendingRequest && n.actorId ? (
        <div className="flex shrink-0 items-center gap-1 self-center">
          <Button
            size="icon-sm"
            className="rounded-full bg-glitch-success text-white hover:bg-glitch-success/90"
            aria-label={t("social.accept")}
            title={t("social.accept")}
            onClick={() => {
              if (!n.read) markRead.mutate(n.id);
              accept.mutate(n.actorId!);
            }}
          >
            <Check />
          </Button>
          <Button
            size="icon-sm"
            variant="outline"
            className="rounded-full"
            aria-label={t("social.decline")}
            title={t("social.decline")}
            onClick={() => {
              if (!n.read) markRead.mutate(n.id);
              remove.mutate(n.actorId!);
            }}
          >
            <X />
          </Button>
        </div>
      ) : null}
      {!n.read ? <span aria-label={t("notif.unread")} className="mt-2 size-2.5 shrink-0 rounded-full bg-glitch-accent" /> : null}
      {!compact ? (
        <div className="absolute top-2 right-2 flex gap-0.5 rounded-lg border border-glitch-border/60 bg-glitch-surface p-0.5 opacity-0 shadow-sm transition-opacity group-hover:opacity-100 group-focus-within:opacity-100 max-sm:hidden">
          {!n.read ? (
            <Button size="icon-sm" variant="ghost" aria-label={t("notif.markRead")} onClick={() => markRead.mutate(n.id)}>
              <Check />
            </Button>
          ) : (
            <Button size="icon-sm" variant="ghost" aria-label={t("notif.read")} disabled>
              <MailOpen />
            </Button>
          )}
          <Button size="icon-sm" variant="ghost" aria-label={t("notif.remove")} onClick={() => hide.mutate(n.id)}>
            <Trash2 />
          </Button>
        </div>
      ) : null}
    </article>
  );
}
