"use client";

import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Ban, FolderTree, Hash, Settings2, ShieldCheck, UserRound, type LucideIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { AuditEvent, CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { getCommunityClient } from "@/lib/community/community-client";
import { auditLogItemToView } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { useProfileRefs } from "@/hooks/live/use-engagement";
import { useFormat, useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/** Actions Community writes to its audit log, with a readable label (audit.actions.*). */
const KNOWN_ACTIONS = new Set([
  "community.created", "community.archived", "community.restored", "community.deleting", "community.ownership_transferred",
  "community.ai_settings_changed", "category.created", "category.updated", "category.archived", "channel.created",
  "channel.updated", "channel.archived", "channel.deleted", "channel.permissions_changed", "member.joined", "member.left",
  "member.kicked", "member.banned", "member.unbanned", "member.roles_changed",
]);

/** Icon and tone per action family (a quick scan of a long log). */
function look(action: string): { icon: LucideIcon; tone: string } {
  if (action === "member.banned" || action === "member.kicked") return { icon: Ban, tone: "bg-rose-500/15 text-rose-300 ring-rose-400/30" };
  if (action.startsWith("member.")) return { icon: UserRound, tone: "bg-emerald-500/15 text-emerald-300 ring-emerald-400/30" };
  if (action.startsWith("channel.permissions") || action.startsWith("community.ownership")) return { icon: ShieldCheck, tone: "bg-amber-500/15 text-amber-200 ring-amber-300/30" };
  if (action.startsWith("channel.")) return { icon: Hash, tone: "bg-sky-500/15 text-sky-300 ring-sky-400/30" };
  if (action.startsWith("category.")) return { icon: FolderTree, tone: "bg-violet-500/15 text-violet-300 ring-violet-400/30" };
  return { icon: Settings2, tone: "bg-glitch-surface-2 text-glitch-muted ring-glitch-border" };
}

export function CommunityAuditTimeline({
  community,
}: {
  community: CommunityWorld;
}) {
  const { accessToken, can } = useLiveCommunityGate();
  return (
    <LiveAudit
      community={community}
      accessToken={accessToken}
      allowed={can("VIEW_AUDIT_LOG")}
    />
  );
}

function LiveAudit({
  community,
  accessToken,
  allowed,
}: {
  community: CommunityWorld;
  accessToken: string | undefined;
  allowed: boolean;
}) {
  const t = useT();
  const fmt = useFormat();
  const [actorQ, setActorQ] = useState("");
  const [actionQ, setActionQ] = useState("");
  const [resourceQ, setResourceQ] = useState("");
  const [selected, setSelected] = useState<AuditEvent | null>(null);

  const q = useQuery({
    queryKey: communityQueryKeys.audit(community.id),
    queryFn: async () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().listAuditLog(accessToken, community.id, {
        limit: 50,
      });
    },
    enabled: Boolean(accessToken) && allowed,
  });

  // Names from Identity (BFF), not raw ids.
  const names = useProfileRefs((q.data?.items ?? []).map((r) => r.actor_user_id));
  const audit = useMemo(
    () => (q.data?.items ?? []).map((row) => auditLogItemToView(row, names.data)),
    [q.data?.items, names.data],
  );
  // The channel an event names, when it is still in the tree (archived ones may not be).
  const channels = useCommunityWorkspaceStore((s) => s.getBundle(community.id)?.channels);
  const target = (ev: AuditEvent) =>
    ev.resourceType === "CHANNEL" ? channels?.find((c) => c.id === ev.resourceId)?.name : undefined;
  const label = (action: string) => (KNOWN_ACTIONS.has(action) ? t(`audit.actions.${action.replace(".", "_")}`) : action);

  const filtered = useMemo(() => {
    const a = actorQ.trim().toLowerCase();
    const act = actionQ.trim().toLowerCase();
    const r = resourceQ.trim().toLowerCase();
    return audit.filter((ev) => {
      if (
        a &&
        !ev.actorLabel.toLowerCase().includes(a) &&
        !ev.actorId.toLowerCase().includes(a)
      )
        return false;
      if (act && !ev.action.toLowerCase().includes(act)) return false;
      if (
        r &&
        !ev.resourceType.toLowerCase().includes(r) &&
        !ev.resourceId.toLowerCase().includes(r)
      )
        return false;
      return true;
    });
  }, [audit, actorQ, actionQ, resourceQ]);

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {t("audit.signIn")}
      </div>
    );
  }
  if (!allowed) {
    return (
      <div className="mx-auto max-w-xl px-4 py-6 text-sm text-glitch-muted">
        {t("audit.noAccess")}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-2xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          {t("audit.title")}
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          {t("audit.subtitle")}
        </p>
      </div>

      {q.isLoading ? (
        <ListSkeleton rows={4} />
      ) : q.isError ? (
        <ErrorState compact description={t("audit.loadFailed")} onRetry={() => void q.refetch()} />
      ) : (
        <>
          <div className="grid gap-2 sm:grid-cols-3">
            <Input
              placeholder={t("audit.filterActor")}
              value={actorQ}
              onChange={(e) => setActorQ(e.target.value)}
              className="border-glitch-border bg-glitch-bg"
            />
            <Input
              placeholder={t("audit.filterAction")}
              value={actionQ}
              onChange={(e) => setActionQ(e.target.value)}
              className="border-glitch-border bg-glitch-bg"
            />
            <Input
              placeholder={t("audit.filterResource")}
              value={resourceQ}
              onChange={(e) => setResourceQ(e.target.value)}
              className="border-glitch-border bg-glitch-bg"
            />
          </div>

          {filtered.length === 0 ? (
            <EmptyState compact icon={ShieldCheck} title={t("audit.empty")} />
          ) : (
            <ol className="mt-2 divide-y divide-glitch-border/50 rounded-2xl border border-glitch-border bg-glitch-surface/40" data-testid="audit-list">
              {filtered.map((ev) => {
                const { icon: Icon, tone } = look(ev.action);
                const ref = names.data?.[ev.actorId];
                return (
                  <li key={ev.id}>
                    <button
                      type="button"
                      className="flex w-full items-center gap-3 px-3 py-2.5 text-left transition-colors hover:bg-glitch-surface focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
                      onClick={() => setSelected(ev)}
                    >
                      <span className={cn("grid size-8 shrink-0 place-items-center rounded-full ring-1", tone)}>
                        <Icon className="size-4" aria-hidden />
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm text-glitch-text">
                          <span className="font-semibold">{ev.actorLabel}</span> {label(ev.action)}
                          {target(ev) ? <span className="font-medium text-glitch-text"> #{target(ev)}</span> : null}
                        </span>
                        {ev.summary && ev.summary !== ev.action ? (
                          <span className="block truncate text-xs text-glitch-muted">{ev.summary}</span>
                        ) : null}
                      </span>
                      <UserAvatar name={ev.actorLabel} dicebearSeed={ref?.avatarSeed ?? null} size="xs" className="max-sm:hidden" />
                      <time dateTime={ev.createdAt} title={fmt.dateTime(ev.createdAt)} className="shrink-0 text-xs text-glitch-muted tabular-nums">
                        {fmt.relative(ev.createdAt)}
                      </time>
                    </button>
                  </li>
                );
              })}
            </ol>
          )}
        </>
      )}

      <Sheet open={Boolean(selected)} onOpenChange={(o) => !o && setSelected(null)}>
        <SheetContent className="border-glitch-border bg-glitch-bg">
          <SheetHeader>
            <SheetTitle>{t("audit.details")}</SheetTitle>
          </SheetHeader>
          {selected ? (
            <dl className="mt-4 space-y-3 px-1 text-sm">
              <div>
                <dt className="text-xs text-glitch-muted">{t("audit.summary")}</dt>
                <dd>{label(selected.action)}{selected.summary !== selected.action ? ` — ${selected.summary}` : ""}</dd>
              </div>
              <div>
                <dt className="text-xs text-glitch-muted">{t("audit.action")}</dt>
                <dd className="font-mono text-xs">{selected.action}</dd>
              </div>
              <div>
                <dt className="text-xs text-glitch-muted">{t("audit.actor")}</dt>
                <dd>
                  {selected.actorLabel}{" "}
                  <span className="text-glitch-muted">({selected.actorId})</span>
                </dd>
              </div>
              <div>
                <dt className="text-xs text-glitch-muted">{t("audit.resource")}</dt>
                <dd>
                  {selected.resourceType} / {selected.resourceId}
                </dd>
              </div>
              <div>
                <dt className="text-xs text-glitch-muted">{t("audit.when")}</dt>
                <dd>{fmt.dateTime(selected.createdAt)}</dd>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setSelected(null)}
              >
                {t("audit.close")}
              </Button>
            </dl>
          ) : null}
        </SheetContent>
      </Sheet>
    </div>
  );
}

