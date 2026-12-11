"use client";

import Link from "next/link";
import { useParams } from "next/navigation";

import { Action } from "@/components/action";
import { Badge, Details, Empty, Id, PageHeader, Panel, Query, Time } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";

type Case = Row & {
  id: string;
  number: number;
  subject: string;
  status: string;
  priority: string;
  assignee_id: string | null;
  target_type: string | null;
  target_id: string | null;
  notes: { id: string; body: string; created_at: string; author_name: string }[];
};

const TARGET: Record<string, string> = { user: "/users/", community: "/communities/", intent: "/billing/intents/", report: "/trust-safety/reports/", broadcast: "/live/", glint: "/content/" };

export default function CasePage() {
  const { t } = useT();
  const { id } = useParams<{ id: string }>();
  const q = useOps<Case>("identity", `cases/${id}`, { every: 60_000 });
  return (
    <Query q={q}>
      {(c) => (
        <>
          <PageHeader
            title={`#${c.number} ${c.subject}`}
            badge={
              <>
                <Badge value={c.status} />
                <Badge value={c.priority} />
              </>
            }
            sub={<Id value={c.id} />}
          >
            <Action name={c.assignee_id ? "case.release" : "case.take"} vars={{ id: c.id }} />
            <Action name="case.update" vars={{ id: c.id, status: c.status, priority: c.priority }} />
          </PageHeader>
          <Panel>
            <Details row={c} fields={["kind", "opened_by_name", "assignee_name", "created_at", "updated_at", "closed_at"]} />
            {c.target_id && (
              <p className="border-t px-4 py-3 text-[13px]">
                {t("f.target_id")}: {c.target_type}{" "}
                {c.target_type && TARGET[c.target_type] ? (
                  <Link className="text-accent hover:underline" href={TARGET[c.target_type] + encodeURIComponent(c.target_id)}>
                    {c.target_id}
                  </Link>
                ) : (
                  <Id value={c.target_id} />
                )}
              </p>
            )}
          </Panel>
          <Panel title={t("case.notes")}>
            {c.notes.length === 0 ? (
              <Empty>{t("empty")}</Empty>
            ) : (
              <ol>
                {c.notes.map((n) => (
                  <li key={n.id} className="border-b p-4 last:border-0">
                    <div className="mb-1 flex gap-2 text-xs text-muted">
                      <span className="font-semibold text-ink">{n.author_name}</span> <Time value={n.created_at} />
                    </div>
                    <p className="text-[13px] whitespace-pre-wrap">{n.body}</p>
                  </li>
                ))}
              </ol>
            )}
          </Panel>
        </>
      )}
    </Query>
  );
}
