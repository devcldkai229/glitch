"use client";

import { useInfiniteQuery } from "@tanstack/react-query";
import { ChevronDown, History, Loader2 } from "lucide-react";
import { useId, useMemo, useState } from "react";

import { ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { useShellUser } from "@/hooks/use-shell-user";
import { useFormat, useT } from "@/i18n/provider";
import { auditActionKey, auditActorLabel, auditReasonKey } from "@/lib/lens/audit";
import { listLensAudit } from "@/lib/lens/api";
import { cn } from "@/lib/utils";

/**
 * Lens activity log for channel managers (lens.audit_events through
 * GET /v1/channels/{id}/lens/audit). Collapsed by default and fetched only
 * when opened; Lens answers 403 to anyone else, so this is an affordance,
 * not the check.
 */
export function LensActivity({ channelId }: { channelId: string }) {
  const t = useT();
  const f = useFormat();
  const me = useShellUser();
  const listId = useId();
  const [open, setOpen] = useState(false);
  const q = useInfiniteQuery({
    queryKey: ["lens", channelId, "audit"] as const,
    initialPageParam: null as string | null,
    queryFn: ({ pageParam, signal }) => listLensAudit(channelId, pageParam, signal),
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    enabled: open,
    staleTime: 15_000,
  });
  const items = useMemo(() => (q.data?.pages ?? []).flatMap((p) => p.items), [q.data]);
  const profiles = useMemo(() => Object.assign({}, ...(q.data?.pages ?? []).map((p) => p.profiles ?? {})), [q.data]);

  return (
    <div className="space-y-2">
      <Button
        type="button"
        size="sm"
        variant="ghost"
        className="w-full justify-between px-2 text-xs"
        aria-expanded={open}
        aria-controls={listId}
        onClick={() => setOpen((v) => !v)}
      >
        <span className="flex items-center gap-1.5">
          <History className="size-3.5" aria-hidden />
          {t("lens.activity.title")}
        </span>
        <ChevronDown className={cn("size-3.5 transition-transform motion-reduce:transition-none", open && "rotate-180")} aria-hidden />
      </Button>
      {open ? (
        <div id={listId} className="space-y-2">
          <p className="text-[11px] text-glitch-muted">{t("lens.activity.hint")}</p>
          {q.isError ? (
            <ErrorState compact title={t("lens.activity.loadFailed")} onRetry={() => void q.refetch()} />
          ) : !q.data ? (
            <div className="h-12 animate-pulse rounded-lg bg-glitch-surface motion-reduce:animate-none" />
          ) : items.length === 0 ? (
            <p className="rounded-lg border border-dashed border-glitch-border/60 px-3 py-3 text-center text-[11px] text-glitch-muted">
              {t("lens.activity.empty")}
            </p>
          ) : (
            <ol className="space-y-1">
              {items.map((e) => {
                const profile = e.actor_id ? profiles[e.actor_id] : null;
                const actor = auditActorLabel(e.actor_type, e.actor_id, me?.id ?? null, profile);
                const reason = auditReasonKey(e.action, e.reason);
                const kind = e.details.kind;
                return (
                  <li key={e.id} className="rounded-md px-2 py-1.5 text-[11px] leading-snug hover:bg-glitch-surface/30">
                    <p className="text-glitch-text">
                      <span className="font-medium" title={profile ? `@${profile.handle}` : (e.actor_id ?? undefined)}>
                        {t(actor.key, actor.params)}
                      </span>{" "}
                      {t(auditActionKey(e.action))}
                      {kind ? <span className="text-glitch-muted"> · {t(`lens.kind.${kind}`)}</span> : null}
                      {e.details.host ? <span className="text-glitch-muted"> · {e.details.host}</span> : null}
                    </p>
                    <p className="text-glitch-muted">
                      <time dateTime={e.at} title={f.dateTime(e.at)}>
                        {f.relative(e.at)}
                      </time>
                      {reason ? <> · {t(reason)}</> : null}
                    </p>
                  </li>
                );
              })}
            </ol>
          )}
          {q.hasNextPage ? (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="w-full text-xs"
              disabled={q.isFetchingNextPage}
              onClick={() => void q.fetchNextPage()}
            >
              {q.isFetchingNextPage ? <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden /> : null}
              {t("lens.loadMore")}
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
