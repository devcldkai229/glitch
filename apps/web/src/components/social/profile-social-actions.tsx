"use client";

import { Check, Clock, Loader2, MessageCircle, UserCheck, UserPlus } from "lucide-react";

import { Button } from "@/components/ui/button";
import { FollowButton } from "@/components/social/follow-button";
import { dmDeniedText, useFriendActions, useFriendRelation, useOpenDM } from "@/hooks/social/use-social";
import { useT } from "@/i18n/provider";

/**
 * "Message" + friend button for a profile (GL-ADR-031). The relation call
 * also says whether a DM may be sent, so the button explains a refusal
 * before the click. The server re-checks everything on send.
 */
export function ProfileSocialActions({ userId, onNavigate }: { userId: string; onNavigate?: () => void }) {
  const t = useT();
  const rel = useFriendRelation(userId);
  const openDM = useOpenDM();
  const { request, accept, remove } = useFriendActions();
  const r = rel.data;
  if (r?.relation === "SELF") return null;
  const deniedText = dmDeniedText(t, r?.dm);
  const canMessage = r ? r.dm === "OK" : true;

  return (
    <div className="flex flex-1 flex-col gap-1.5">
      <div className="flex gap-2">
        <Button
          type="button"
          className="flex-1 gap-1.5 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
          disabled={!canMessage || openDM.isPending || rel.isPending}
          title={deniedText ?? t("social.message")}
          onClick={() => {
            onNavigate?.();
            openDM.mutate(userId);
          }}
        >
          {openDM.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <MessageCircle className="size-4" aria-hidden />}
          {t("social.message")}
        </Button>
        {r?.relation === "NONE" ? (
          <Button type="button" variant="outline" className="gap-1.5" onClick={() => request.mutate(userId)} disabled={request.isPending}>
            <UserPlus className="size-4" aria-hidden />
            {t("social.addFriend")}
          </Button>
        ) : r?.relation === "INCOMING" ? (
          <Button type="button" className="gap-1.5 bg-glitch-success text-white hover:bg-glitch-success/90" onClick={() => accept.mutate(userId)}>
            <Check className="size-4" aria-hidden />
            {t("social.accept")}
          </Button>
        ) : r?.relation === "OUTGOING" ? (
          <Button
            type="button"
            variant="outline"
            className="gap-1.5 text-glitch-muted"
            title={t("social.cancelRequest")}
            onClick={() => remove.mutate(userId)}
          >
            <Clock className="size-4" aria-hidden />
            {t("social.requestPending")}
          </Button>
        ) : r?.relation === "FRIENDS" ? (
          <span className="inline-flex items-center gap-1.5 rounded-lg border border-glitch-success/40 bg-glitch-success/10 px-3 text-sm font-medium text-glitch-success">
            <UserCheck className="size-4" aria-hidden />
            {t("social.isFriend")}
          </span>
        ) : null}
      </div>
      {deniedText && r?.dm !== "OK" ? <p className="text-[11px] text-glitch-muted">{deniedText}</p> : null}
      <FollowButton userId={userId} />
    </div>
  );
}
