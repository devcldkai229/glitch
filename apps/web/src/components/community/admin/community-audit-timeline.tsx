"use client";

import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { AuditEvent, CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { getCommunityClient } from "@/lib/community/community-client";
import { auditLogItemToView } from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { ListSkeleton } from "@/components/common/states";
import { useFormat, useT } from "@/i18n/provider";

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

  const audit = useMemo(
    () => (q.data?.items ?? []).map((row) => auditLogItemToView(row)),
    [q.data?.items],
  );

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
        <p className="text-sm text-glitch-muted">
          {q.error instanceof Error ? q.error.message : t("audit.loadFailed")}
        </p>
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

          <ol className="relative space-y-0 border-l border-glitch-border/80 pl-4">
            {filtered.map((ev) => (
              <li key={ev.id} className="relative pb-6">
                <span className="absolute -left-[1.15rem] top-1 size-2.5 rounded-full bg-glitch-accent" />
                <button
                  type="button"
                  className="w-full text-left"
                  onClick={() => setSelected(ev)}
                >
                  <p className="text-sm font-medium text-glitch-text">
                    {ev.summary}
                  </p>
                  <p className="mt-0.5 text-xs text-glitch-muted">
                    {ev.actorLabel} · {ev.action} ·{" "}
                    {fmt.dateTime(ev.createdAt)}
                  </p>
                </button>
              </li>
            ))}
            {filtered.length === 0 ? (
              <li className="text-sm text-glitch-muted">{t("audit.empty")}</li>
            ) : null}
          </ol>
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
                <dd>{selected.summary}</dd>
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

