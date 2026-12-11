"use client";

import { Eye } from "lucide-react";
import { useParams } from "next/navigation";
import { useState } from "react";

import { Action } from "@/components/action";
import { Badge, Button, Details, Empty, Id, PageHeader, Panel, Query, Table } from "@/components/ui";
import { useT } from "@/i18n";
import { useOps, type Row } from "@/lib/api";

type Report = Row & { id: string; message_id: string; state: string; reason: string };
type Evidence = Row & { body_text: string | null; attachments: unknown; message_status: string; author_user_id: string };

/** What was reported, hidden until the reviewer chooses to look. */
function EvidencePanel({ e }: { e: Evidence }) {
  const { t } = useT();
  const [show, setShow] = useState(false);
  const files = Array.isArray(e.attachments) ? (e.attachments as Row[]) : [];
  return (
    <Panel
      title={t("evidence")}
      actions={
        <Button aria-pressed={show} onClick={() => setShow(!show)}>
          <Eye className="size-3.5" aria-hidden /> {t(show ? "hide" : "evidence.show")}
        </Button>
      }
    >
      <Details row={e} fields={["author_user_id", "message_status", "message_at", "captured_at"]} />
      <div className="border-t p-4 text-[13px]">
        {show ? (
          <>
            <p className="break-words whitespace-pre-wrap">{e.body_text || "—"}</p>
            {files.length > 0 && (
              <ul className="mt-3 list-disc pl-5 text-muted">
                {files.map((x, i) => (
                  <li key={i}>{String(x.file_name ?? x.filename ?? x.name ?? x.id ?? "?")}</li>
                ))}
              </ul>
            )}
          </>
        ) : (
          <p className="text-muted">{t("evidence.hidden")}</p>
        )}
      </div>
    </Panel>
  );
}

export default function ReportPage() {
  const { t } = useT();
  const { id } = useParams<{ id: string }>();
  // Every read of evidence is audited, so it is never polled.
  const q = useOps<{ report: Report; evidence: Evidence | null; reports: Row[] }>("messaging", `reports/${id}`);
  return (
    <Query q={q}>
      {({ report: r, evidence: e, reports }) => (
        <>
          <PageHeader title={`${t("report")}: ${r.reason}`} badge={<Badge value={r.state} />} sub={<Id value={r.id} />}>
            {r.state === "OPEN" && <Action name="report.dismiss" vars={{ id: r.id }} />}
            {r.state === "OPEN" && <Action name="report.resolve" vars={{ id: r.id }} />}
            {e?.message_status !== "DELETED" && e?.message_status !== "GONE" && <Action name="message.remove" vars={{ id: r.message_id }} />}
            {e && <Action name="user.suspend" vars={{ id: e.author_user_id }} />}
            <Action name="case.new" vars={{ target_type: "report", target_id: r.id, kind: "SAFETY" }} />
          </PageHeader>
          {e ? (
            <EvidencePanel key={r.id} e={e} />
          ) : (
            <Panel title={t("evidence")}>
              <Empty>{t("evidence.none")}</Empty>
            </Panel>
          )}
          <Panel title={t("report")}>
            <Details row={r} fields={["community_id", "channel_id", "message_id", "reporter_id", "note", "created_at", "resolved_at"]} />
          </Panel>
          <Panel title={t("reports.same")}>
            <Table rows={reports} cols={["reporter_id", "reason", "note", "state", "created_at"]} />
          </Panel>
        </>
      )}
    </Query>
  );
}
