"use client";

import { Clock, Loader2, Rss, UserCheck } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { useFollowAction, useFollowRelation } from "@/hooks/use-follows";
import { useFormat, useT } from "@/i18n/provider";

/**
 * One-way follow (GL-ADR-039): Follow → Requested (private accounts approve)
 * → Following. Identity decides and blocks always win; counts are the
 * profile owner's public totals.
 */
export function FollowButton({ userId }: { userId: string }) {
  const t = useT();
  const fmt = useFormat();
  const rel = useFollowRelation(userId);
  const act = useFollowAction();
  const r = rel.data;
  if (rel.isError) return null;
  const state = r?.following ?? null;
  const run = (op: "follow" | "unfollow") => act.mutate({ op, userId }, { onError: () => toast.error(t("glints.follow.error")) });
  return (
    <div className="flex flex-wrap items-center gap-2 text-xs text-glitch-muted">
      {state === "ACCEPTED" ? (
        <Button type="button" size="sm" variant="outline" className="gap-1.5" aria-pressed title={t("glints.follow.unfollow")} onClick={() => run("unfollow")} disabled={act.isPending}>
          <UserCheck className="size-4" aria-hidden /> {t("glints.follow.following")}
        </Button>
      ) : state === "PENDING" ? (
        <Button type="button" size="sm" variant="outline" className="gap-1.5 text-glitch-muted" title={t("glints.follow.unfollow")} onClick={() => run("unfollow")} disabled={act.isPending}>
          <Clock className="size-4" aria-hidden /> {t("glints.follow.requested")}
        </Button>
      ) : (
        <Button type="button" size="sm" variant="outline" className="gap-1.5" onClick={() => run("follow")} disabled={act.isPending || rel.isPending}>
          {act.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <Rss className="size-4" aria-hidden />}
          {t("glints.follow.follow")}
        </Button>
      )}
      {r ? (
        <>
          <span>{t("glints.follow.followers", { count: r.followers_count, n: fmt.number(r.followers_count) })}</span>
          <span aria-hidden>·</span>
          <span>{t("glints.follow.followingCount", { count: fmt.number(r.following_count) })}</span>
          {r.followed_by === "ACCEPTED" ? <span className="rounded-full bg-glitch-surface-2 px-2 py-0.5">{t("glints.follow.followsYou")}</span> : null}
        </>
      ) : null}
    </div>
  );
}
