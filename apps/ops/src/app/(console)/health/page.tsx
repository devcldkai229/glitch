"use client";

import { useQuery } from "@tanstack/react-query";

import { Button, Need, PageHeader, Panel, Query, Table, Time } from "@/components/ui";
import { useT } from "@/i18n";
import { call, useOps, type ApiError, type Row } from "@/lib/api";
import { usePerms } from "@/lib/session";

/** Services with a transactional outbox. */
const QUEUES = ["community", "messaging", "publishing", "broadcast", "commerce", "payment"];

type Health = { checked_at: string; items: Row[] };

function Services() {
  const { t } = useT();
  const q = useQuery<Health, ApiError>({ queryKey: ["health"], queryFn: async () => (await call<Health>("/api/platform/health")).body });
  return (
    <Panel
      title={t("health.services")}
      actions={
        <Button onClick={() => void q.refetch()} disabled={q.isFetching}>
          {t("refresh")}
        </Button>
      }
    >
      <Query q={q}>
        {(d) => (
          <>
            <Table rows={d.items.map((x) => ({ ...x, id: x.service }))} cols={["service", "status", "latency_ms"]} />
            <p className="border-t px-4 py-2 text-xs text-muted">
              {t("health.at")} <Time value={d.checked_at} />. {t("health.note")}
            </p>
          </>
        )}
      </Query>
    </Panel>
  );
}

function Queue({ service }: { service: string }) {
  const q = useOps<{ items: Row[] }>(service, "queue", { every: 60_000 });
  return (
    <Panel title={service}>
      <Query q={q}>{(d) => <Table rows={d.items} cols={["name", "pending", "oldest_seconds", "dead"]} />}</Query>
    </Panel>
  );
}

export default function HealthPage() {
  const { t } = useT();
  const { can } = usePerms();
  return (
    <>
      <PageHeader title={t("p.health")} sub={t("p.health.d")} />
      <Need any={["platform.health.read", "platform.queue.read"]}>
        {can("platform.health.read") && <Services />}
        {can("platform.queue.read") && (
          <>
            <h2 className="mb-2 font-semibold">{t("health.queues")}</h2>
            <div className="grid gap-x-4 lg:grid-cols-2">
              {QUEUES.map((s) => (
                <Queue key={s} service={s} />
              ))}
            </div>
          </>
        )}
      </Need>
    </>
  );
}
